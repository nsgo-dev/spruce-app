package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/width"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
)

// jsonVersion is the version of the JSON output.
const jsonVersion = 1

// output is the one JSON object a command writes with --json. Fields a command does not produce are left out.
type output struct {
	Version         int                     `json:"version"`
	Command         string                  `json:"command,omitempty"`
	Error           string                  `json:"error,omitempty"`
	App             *versionInfo            `json:"app,omitempty"`
	Scan            *cleanup.ScanResult     `json:"scan,omitempty"`
	Recommendations []advice.Recommendation `json:"recommendations,omitzero"`
	Headline        *int64                  `json:"headline,omitempty"`
	Plan            *Plan                   `json:"plan,omitempty"`
	Result          *CleanResult            `json:"result,omitempty"`
	Projects        []devjunk.Project       `json:"projects,omitzero"`
	Runs            []HistoryRun            `json:"runs,omitzero"`
	Restore         *RestorePlan            `json:"restore,omitempty"`
	Restored        *app.RestoreOutcome     `json:"restored,omitempty"`
}

// versionInfo is the version command's output.
type versionInfo struct {
	Version     string `json:"version"`
	Development bool   `json:"development"`
}

// CleanResult is what a clean did, with the history run that records it.
type CleanResult struct {
	cleanup.CleanResult
	RunID string `json:"runId,omitempty"`
	// Undo is what 放回原处 can put back; nil when nothing.
	Undo *history.UndoInfo `json:"undo,omitempty"`
}

// HistoryRun is a recorded run and whether restore can still put it back.
type HistoryRun struct {
	history.Run
	Title      string `json:"title"`
	Restorable bool   `json:"restorable"`
}

// RestorePlan is what restore would put back.
type RestorePlan struct {
	RunID string        `json:"runId"`
	Items int           `json:"items"`
	Bytes int64         `json:"bytes"`
	Moves []RestoreItem `json:"moves"`
}

// RestoreItem is one item restore would put back.
type RestoreItem struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Dir  bool   `json:"dir"`
}

// writeJSON writes o, stamped with the version and the command, as the command's output.
func (r *run) writeJSON(o output) {
	o.Version, o.Command = jsonVersion, r.command
	r.encode(contract(o))
}

// contract returns o without what Spruce adds to the scans and runs it saves for its own pages (Category.Effect, Item.Label, Run.Lines and the reasons other than a missing Full Disk Access) and with every text in Simplified Chinese whatever the app's language, so the output of jsonVersion stays what scripts know. What o points to is not changed.
func contract(o output) output {
	if o.Scan != nil {
		scan := *o.Scan
		scan.Categories = slices.Clone(scan.Categories)
		for i := range scan.Categories {
			c := &scan.Categories[i]
			c.Title, c.Description, c.Warning, c.Effect = plain(c.Title), plain(c.Description), plain(c.Warning), msg.Msg{}
			c.Items = slices.Clone(c.Items)
			for j := range c.Items {
				it := &c.Items[j]
				it.Label, it.Note, it.Hold = "", plain(it.Note), plain(it.Hold)
			}
		}
		scan.Sources = slices.Clone(scan.Sources)
		for i := range scan.Sources {
			scan.Sources[i].Error = plain(scan.Sources[i].Error)
		}
		o.Scan = &scan
	}
	o.Projects = slices.Clone(o.Projects)
	for i := range o.Projects {
		o.Projects[i].Hold = plain(o.Projects[i].Hold)
	}
	o.Recommendations = slices.Clone(o.Recommendations)
	for i := range o.Recommendations {
		r := &o.Recommendations[i]
		r.Title, r.Reason, r.Reason2, r.Consequence, r.Effect = plain(r.Title), plain(r.Reason), plain(r.Reason2), plain(r.Consequence), plain(r.Effect)
	}
	if o.Result != nil {
		res := *o.Result
		res.Failed, res.Categories = slices.Clone(res.Failed), slices.Clone(res.Categories)
		for i := range res.Failed {
			res.Failed[i].Reason = plain(res.Failed[i].Reason)
		}
		for i := range res.Categories {
			res.Categories[i].Title = plain(res.Categories[i].Title)
		}
		o.Result = &res
	}
	if o.Restored != nil {
		out := *o.Restored
		out.Reasons = slices.Clone(out.Reasons)
		for i := range out.Reasons {
			out.Reasons[i] = plain(out.Reasons[i])
		}
		o.Restored = &out
	}
	o.Runs = slices.Clone(o.Runs)
	for i := range o.Runs {
		run := &o.Runs[i]
		run.Lines, run.Results = nil, slices.Clone(run.Results)
		for j := range run.Results {
			run.Results[j].Msg = msg.Msg{}
			if run.Results[j].Reason != taskresult.ReasonFullDiskAccess {
				run.Results[j].Reason = ""
			}
		}
	}
	return o
}

// plain is m as --json writes it.
func plain(m msg.Msg) msg.Msg { return msg.Raw(engmsg.Stored(m)) }

// writeError writes {"version":1,"error":msg}.
func (r *run) writeError(msg string) {
	r.encode(output{Version: jsonVersion, Error: msg})
}

func (r *run) encode(o output) {
	enc := json.NewEncoder(r.stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(o); err != nil {
		r.note(r.say().ErrorLine(r.say().WriteFailed(err.Error())))
	}
}

// table writes aligned columns, wide characters (Chinese) counting two cells.
type table struct {
	rows [][]string
	// right are the columns aligned right (sizes and counts).
	right map[int]bool
}

func (t *table) add(cells ...string) { t.rows = append(t.rows, cells) }

func (t *table) write(w io.Writer) {
	var widths []int
	for _, row := range t.rows {
		for i, c := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], cells(c))
		}
	}
	for _, row := range t.rows {
		var b strings.Builder
		for i, c := range row {
			pad := strings.Repeat(" ", widths[i]-cells(c))
			last := i == len(row)-1
			switch {
			case t.right[i]:
				b.WriteString(pad + c)
			case last:
				b.WriteString(c)
			default:
				b.WriteString(c + pad)
			}
			if !last {
				b.WriteString("  ")
			}
		}
		fmt.Fprintln(w, strings.TrimRight(b.String(), " "))
	}
}

// cells is how many terminal cells s takes: two for East Asian wide and fullwidth characters, one for the rest.
func cells(s string) int {
	n := 0
	for _, r := range s {
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			n += 2
		default:
			n++
		}
	}
	return n
}

// short writes p with the home folder as "~".
func (r *run) short(p string) string {
	home := r.d.Home
	if home == "" {
		return p
	}
	if rel, err := filepath.Rel(home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		if rel == "." {
			return "~"
		}
		return "~" + string(filepath.Separator) + rel
	}
	return p
}

// when writes t for a list: the date and time of day.
func when(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04")
}

// progress rewrites one status line on stderr while a scan or clean runs, only when stderr is a terminal.
type progress struct {
	w     io.Writer
	on    bool
	shown int
}

func (r *run) newProgress() *progress {
	return &progress{w: r.stderr, on: terminal(r.stderr)}
}

// show replaces the line with s.
func (p *progress) show(s string) {
	if !p.on {
		return
	}
	n := cells(s)
	fmt.Fprint(p.w, "\r"+s+strings.Repeat(" ", max(p.shown-n, 0)))
	p.shown = n
}

// clear removes the line.
func (p *progress) clear() {
	if !p.on || p.shown == 0 {
		return
	}
	fmt.Fprint(p.w, "\r"+strings.Repeat(" ", p.shown)+"\r")
	p.shown = 0
}

// terminal reports whether w is a terminal (a character device).
func terminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// percent is a progress event's share done, 0 to 100.
func percent(p cleanup.Progress) int {
	if p.Total <= 0 {
		return 0
	}
	return min(p.Done*100/p.Total, 100)
}

// size writes a byte count as the file manager does.
func size(n int64) string { return format.Bytes(n) }
