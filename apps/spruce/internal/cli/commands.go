package cli

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/cli/locales"
	"spruce/apps/spruce/internal/engine/advice"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/devjunk"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/rules"
	"spruce/apps/spruce/internal/engmsg"
	"spruce/apps/spruce/internal/ui/format"
)

// sourceTitles are the sources' names, as 概览's 按类别查看 shows them.
var sourceTitles = map[string]text{
	"system-junk": locales.Messages.SourceSystemJunk,
	"dev-junk":    locales.Messages.SourceDevJunk,
	"installers":  locales.Messages.SourceInstallers,
}

// sourceTitle is the name of source in m's language, "" for one there is not.
func sourceTitle(m locales.Messages, source string) string {
	if title, ok := sourceTitles[source]; ok {
		return title(m)
	}
	return ""
}

// cliDetail is the first Details line of a clean the command line ran.
var cliDetail = msg.New("app.commandLine", nil)

// listLimit is how many items of a category, or of a restore, the text output lists; --json lists them all.
const listLimit = 10

// flagsDone handles what parse returned: help for -h, a usage error otherwise. It reports whether the command should stop, with its exit code.
func (r *run) flagsDone(err error) (int, bool) {
	switch {
	case err == nil:
		return 0, false
	case errors.Is(err, flag.ErrHelp):
		return r.help([]string{r.command}), true
	}
	return r.usage(err, r.command), true
}

// noArgs refuses positional arguments of a command that takes none.
func (r *run) noArgs(pos []string) (int, bool) {
	if len(pos) == 0 {
		return 0, false
	}
	return r.usage(extraArgument(pos[0]), r.command), true
}

// extraArgument refuses arg, one more argument than the command takes.
func extraArgument(arg string) error {
	return failure(func(m locales.Messages) string { return m.ExtraArgument(strconv.Quote(arg)) })
}

// check runs the merged scan with progress on stderr and says on stderr what the result misses. partial is set when a source failed.
func (r *run) check(eng Engine) (res cleanup.ScanResult, partial bool, err error) {
	p, m := r.newProgress(), r.say()
	p.show(m.Checking())
	res, err = eng.Scan(r.ctx, func(ev cleanup.Progress) {
		p.show(m.CheckingPercent(percent(ev)))
	})
	p.clear()
	if err != nil {
		return res, false, err
	}
	for _, s := range res.Sources {
		if s.Status == cleanup.SourceFailed {
			partial = true
			r.note(m.SourceFailed(sourceTitle(m, s.ID), engmsg.Render(r.d.Language, s.Error)))
		}
	}
	if res.Denied > 0 {
		if r.d.GOOS == "darwin" {
			// Run from a terminal, the privacy permissions are the terminal's, not Spruce.app's.
			r.note(m.DeniedTerminal(int(res.Denied)))
		} else {
			r.note(m.Denied(int(res.Denied)))
		}
	}
	return res, partial, nil
}

// cards derives the recommendation cards of res, their reasons written out in the language of the output.
func (r *run) cards(eng Engine, res cleanup.ScanResult) []advice.Recommendation {
	var apps []string
	if hasItems(res, "installers") {
		var err error
		if apps, err = eng.InstalledApps(r.ctx); err != nil {
			apps = nil
		}
	}
	now, f := r.d.Now(), format.In(r.outLang())
	recs := advice.Derive(res, advice.Inputs{Now: now, InstalledApps: apps, Windows: r.d.GOOS == "windows", Home: r.d.Home, InstallerRoots: eng.Settings().Cleanup.InstallerRoots})
	for i := range recs {
		recs[i].Reason = recs[i].ReasonWith(func(t time.Time, kind advice.TimeKind) string {
			if kind == advice.TimeDate {
				return f.MonthDay(t, now)
			}
			return f.Relative(t, now)
		})
	}
	return recs
}

// hasItems reports whether a category of source has items in res.
func hasItems(res cleanup.ScanResult, source string) bool {
	for _, c := range res.Categories {
		if len(c.Items) > 0 && (c.Source == source || strings.HasPrefix(c.ID, source+":")) {
			return true
		}
	}
	return false
}

// done is the exit code of a command that ran to its end: ExitInterrupted once ctx ended, ExitPartial when partial.
func (r *run) done(partial bool) int {
	switch {
	case r.ctx.Err() != nil:
		return ExitInterrupted
	case partial:
		return ExitPartial
	}
	return ExitOK
}

func (r *run) scan(args []string) int {
	fs := newFlags("scan")
	var sources list
	fs.Var(&sources, "source", "")
	fs.BoolVar(&r.json, "json", r.json, "")
	pos, err := parse(fs, args)
	if code, stop := r.flagsDone(err); stop {
		return code
	}
	if code, stop := r.noArgs(pos); stop {
		return code
	}
	if err := checkSources(sources); err != nil {
		return r.usage(err, r.command)
	}
	eng, err := r.engine(sourcesOrNil(sources))
	if err != nil {
		return r.fail(err)
	}
	res, partial, err := r.check(eng)
	if err != nil {
		return r.fail(err)
	}
	if r.json {
		r.writeJSON(output{Scan: &res})
		return r.done(partial)
	}
	m := r.say()
	t := &table{right: map[int]bool{2: true, 3: true}}
	t.add(m.ColumnCategory(), m.ColumnName(), m.ColumnSize(), m.ColumnItems())
	for _, c := range res.Categories {
		if len(c.Items) > 0 {
			t.add(c.ID, engmsg.Render(r.d.Language, c.Title), size(c.Size), fmt.Sprint(len(c.Items)))
		}
	}
	if len(t.rows) == 1 {
		fmt.Fprintln(r.stdout, m.NothingFound())
		return r.done(partial)
	}
	t.write(r.stdout)
	fmt.Fprintf(r.stdout, "\n%s\n", m.ScanTotal(size(res.Size), res.Items))
	return r.done(partial)
}

func (r *run) recommendations(args []string) int {
	fs := newFlags("recommendations")
	fs.BoolVar(&r.json, "json", r.json, "")
	pos, err := parse(fs, args)
	if code, stop := r.flagsDone(err); stop {
		return code
	}
	if code, stop := r.noArgs(pos); stop {
		return code
	}
	eng, err := r.engine(nil)
	if err != nil {
		return r.fail(err)
	}
	res, partial, err := r.check(eng)
	if err != nil {
		return r.fail(err)
	}
	recs := r.cards(eng, res)
	headline := advice.Headline(recs)
	if r.json {
		r.writeJSON(output{Scan: &res, Recommendations: recs, Headline: &headline})
		return r.done(partial)
	}
	m := r.say()
	if len(recs) == 0 {
		fmt.Fprintln(r.stdout, m.NothingToClean())
		return r.done(partial)
	}
	fmt.Fprintf(r.stdout, "%s\n\n", m.Headline(size(headline), len(recs)))
	t := &table{right: map[int]bool{2: true}}
	t.add(m.ColumnRecommendation(), m.ColumnTitle(), m.ColumnSize(), m.ColumnAction(), m.ColumnReason())
	for _, rec := range recs {
		reason := engmsg.Render(r.d.Language, rec.Reason)
		if !rec.Reason2.IsZero() {
			reason = m.TwoReasons(reason, engmsg.Render(r.d.Language, rec.Reason2))
		}
		t.add(rec.ID, engmsg.Render(r.d.Language, rec.Title), size(rec.Bytes), r.actionText(rec), reason)
	}
	t.write(r.stdout)
	return r.done(partial)
}

// actionText is what acting on a card does.
func (r *run) actionText(rec advice.Recommendation) string {
	m := r.say()
	switch rec.Action {
	case advice.ActionTrash:
		return m.ActionTrash(r.trash())
	case advice.ActionDelete:
		return m.ActionDelete()
	case advice.ActionCommand:
		return m.ActionCommand(rec.Command)
	}
	return m.ActionMixed()
}

func (r *run) clean(args []string) int {
	fs := newFlags("clean")
	var sources, categories list
	var older age
	var yes, dryRun bool
	fs.Var(&categories, "category", "")
	fs.Var(&sources, "source", "")
	fs.Var(&older, "older-than", "")
	fs.BoolVar(&yes, "yes", false, "")
	fs.BoolVar(&dryRun, "dry-run", false, "")
	fs.BoolVar(&r.json, "json", r.json, "")
	pos, err := parse(fs, args)
	if code, stop := r.flagsDone(err); stop {
		return code
	}
	if yes && dryRun {
		return r.usage(failure(locales.Messages.YesAndDryRun), r.command)
	}
	if err := checkSources(sources); err != nil {
		return r.usage(err, r.command)
	}
	for _, id := range pos {
		if !advice.KnownID(id) {
			return r.usage(failure(func(m locales.Messages) string { return m.UnknownCard(strconv.Quote(id)) }), r.command)
		}
	}
	for _, id := range categories {
		src, rest, ok := strings.Cut(id, ":")
		if !ok || rest == "" || !slices.Contains(sourceIDs, src) {
			return r.usage(failure(func(m locales.Messages) string { return m.UnknownCategory(strconv.Quote(id)) }), r.command)
		}
		if len(sources) > 0 && !slices.Contains(sources, src) {
			return r.usage(failure(func(m locales.Messages) string { return m.CategoryOutside(strconv.Quote(id)) }), r.command)
		}
	}
	sel := Selection{Cards: pos, Categories: categories, OlderThan: time.Duration(older)}

	eng, err := r.engine(sourcesOrNil(sources))
	if err != nil {
		return r.fail(err)
	}
	if yes {
		eng.RecoverInterrupted(r.ctx)
	}
	res, partial, err := r.check(eng)
	if err != nil {
		return r.fail(err)
	}
	recs := r.cards(eng, res)
	plan := buildPlan(res, recs, sel, r.d.Now())
	m := r.say()
	if len(plan.Missing) > 0 {
		r.note(m.NotFound(strings.Join(plan.Missing, m.IdSeparator())))
	}
	held := len(plan.Held) > 0
	if !yes || plan.Empty() {
		if r.json {
			r.writeJSON(output{Scan: &res, Recommendations: recs, Plan: &plan})
		} else {
			r.printPlan(plan)
		}
		if !yes && !dryRun && !plan.Empty() {
			r.note(m.NotCleaned())
		}
		// Nothing was cleaned: a dry run succeeds whatever it would hold back; --yes with only held items did part of nothing.
		return r.done(partial || (yes && held))
	}

	if !r.json {
		// The plan comes first, so the terminal shows what is about to be deleted or moved, and how, before anything happens; it also lists the held items.
		r.printPlan(plan)
		fmt.Fprintln(r.stdout)
	}
	p := r.newProgress()
	p.show(m.Cleaning())
	run, err := eng.Clean(r.ctx, plan.Request, app.CleanOptions{Detail: cliDetail}, func(ev cleanup.Progress) {
		if ev.Total > 0 {
			p.show(m.CleaningProgress(ev.Done, ev.Total))
		}
	})
	p.clear()
	if err != nil {
		return r.fail(err)
	}
	out := CleanResult{CleanResult: run.Result, RunID: run.RunID, Undo: run.Undo}
	if r.json {
		r.writeJSON(output{Scan: &res, Recommendations: recs, Plan: &plan, Result: &out})
	} else {
		r.printResult(out)
	}
	if run.NotRecorded {
		r.note(engmsg.Render(r.d.Language, app.NotRecordedText))
	}
	return r.done(partial || held || len(run.Result.Failed) > 0 || run.Result.Interrupted)
}

// deletionText is how a plan's category is cleaned.
func (r *run) deletionText(c PlanCategory) string {
	m := r.say()
	switch {
	case c.Command != "":
		return m.ActionCommand(c.Command)
	case c.Kind == cleanup.KindTrash:
		return m.DeletionEmptyTrash(r.trash())
	case c.Deletion == cleanup.DeleteTrash:
		return m.ActionTrash(r.trash())
	}
	return m.DeletionPermanent()
}

// printPlan writes what a clean would do.
func (r *run) printPlan(plan Plan) {
	m := r.say()
	if plan.Empty() {
		fmt.Fprintln(r.stdout, m.NothingToClean())
		if len(plan.Held) > 0 {
			r.printHeld(plan.Held)
		}
		return
	}
	head := m.Plan(plan.Items, size(plan.Bytes))
	if plan.Trash > 0 && plan.Trash < plan.Bytes {
		head = m.PlanTrash(plan.Items, size(plan.Bytes), size(plan.Trash), r.trash())
	}
	fmt.Fprintln(r.stdout, head)
	for _, c := range plan.Categories {
		fmt.Fprintf(r.stdout, "\n%s\n", m.PlanCategory(engmsg.Render(r.d.Language, c.title), c.ID, r.deletionText(c), len(c.Items), size(c.Bytes)))
		t := &table{right: map[int]bool{0: true}}
		for i, it := range c.Items {
			if i == listLimit {
				break
			}
			t.add("  "+size(it.Size), r.short(it.Path))
		}
		t.write(r.stdout)
		if n := len(c.Items) - listLimit; n > 0 {
			fmt.Fprintf(r.stdout, "  %s\n", m.More(n))
		}
	}
	if len(plan.Held) > 0 {
		fmt.Fprintln(r.stdout)
		r.printHeld(plan.Held)
	}
}

// printHeld writes the items a selection named that are never cleaned.
func (r *run) printHeld(items []PlanItem) {
	m := r.say()
	fmt.Fprintln(r.stdout, m.Held(len(items)))
	for i, it := range items {
		if i == listLimit {
			fmt.Fprintf(r.stdout, "  %s\n", m.More(len(items)-listLimit))
			break
		}
		fmt.Fprintf(r.stdout, "  %s\n", m.ItemReason(r.short(it.Path), engmsg.Render(r.d.Language, it.hold)))
	}
}

// printResult writes what a clean did.
func (r *run) printResult(out CleanResult) {
	res, m := out.CleanResult, r.say()
	line := m.Cleaned(res.Removed, len(res.Failed))
	switch {
	case res.Freed > 0 && res.Trashed > 0:
		line = m.CleanedFreedTrashed(res.Removed, size(res.Freed), size(res.Trashed), r.trash(), len(res.Failed))
	case res.Freed > 0:
		line = m.CleanedFreed(res.Removed, size(res.Freed), len(res.Failed))
	case res.Trashed > 0:
		line = m.CleanedTrashed(res.Removed, size(res.Trashed), r.trash(), len(res.Failed))
	}
	fmt.Fprintln(r.stdout, line)
	for i, f := range res.Failed {
		if i == listLimit {
			fmt.Fprintf(r.stdout, "  %s\n", m.MoreFailed(len(res.Failed)-listLimit))
			break
		}
		reason := engmsg.Render(r.d.Language, f.Reason)
		if f.Path != "" {
			reason = m.ItemReason(r.short(f.Path), reason)
		}
		fmt.Fprintf(r.stdout, "  %s\n", reason)
	}
	if res.Interrupted {
		fmt.Fprintln(r.stdout, m.CleanStopped())
	}
	if out.RunID != "" {
		fmt.Fprintln(r.stdout, m.Recorded(out.RunID))
	}
	if out.Undo != nil && out.RunID != "" {
		fmt.Fprintln(r.stdout, m.RestoreHint(out.RunID, out.Undo.Items))
	}
}

func (r *run) projects(args []string) int {
	fs := newFlags("projects")
	fs.BoolVar(&r.json, "json", r.json, "")
	pos, err := parse(fs, args)
	if code, stop := r.flagsDone(err); stop {
		return code
	}
	if code, stop := r.noArgs(pos); stop {
		return code
	}
	eng, err := r.engine([]string{"dev-junk"})
	if err != nil {
		return r.fail(err)
	}
	res, partial, err := r.check(eng)
	if err != nil {
		return r.fail(err)
	}
	projects := devjunk.GroupProjects(res)
	if projects == nil {
		projects = []devjunk.Project{}
	}
	if r.json {
		r.writeJSON(output{Projects: projects})
		return r.done(partial)
	}
	m := r.say()
	if len(projects) == 0 {
		if len(eng.Settings().Cleanup.DevProjectRoots) == 0 {
			fmt.Fprintln(r.stdout, m.NoProjectFolders())
		} else {
			fmt.Fprintln(r.stdout, m.NoBuildOutput())
		}
		return r.done(partial)
	}
	now, f := r.d.Now(), format.In(r.d.Language)
	t := &table{right: map[int]bool{3: true}}
	t.add(m.ColumnProject(), m.ColumnLastActive(), "Git", m.ColumnSize(), m.ColumnBuildOutput(), m.ColumnNote())
	for _, p := range projects {
		// A dirty project's hold says what its Git column says already.
		note := engmsg.Render(r.d.Language, p.Hold)
		if p.Git == cleanup.GitDirty {
			note = ""
		}
		t.add(p.Label, f.Relative(p.LastActive, now), gitText(m, p.Git), size(p.Size), strings.Join(p.Kinds, " · "), note)
	}
	t.write(r.stdout)
	return r.done(partial)
}

// gitText is what git says about a project.
func gitText(m locales.Messages, g cleanup.GitState) string {
	switch g {
	case cleanup.GitClean:
		return m.GitClean()
	case cleanup.GitDirty:
		return m.GitDirty()
	case cleanup.GitNone:
		return m.GitNone()
	}
	return m.GitUnknown()
}

func (r *run) history(args []string) int {
	fs := newFlags("history")
	limit := fs.Int("limit", 20, "")
	fs.BoolVar(&r.json, "json", r.json, "")
	pos, err := parse(fs, args)
	if code, stop := r.flagsDone(err); stop {
		return code
	}
	if code, stop := r.noArgs(pos); stop {
		return code
	}
	if *limit < 1 || *limit > history.MaxRuns {
		return r.usage(failure(func(m locales.Messages) string { return m.BadLimit(history.MaxRuns) }), r.command)
	}
	eng, err := r.engine(nil)
	if err != nil {
		return r.fail(err)
	}
	eng.RecoverInterrupted(r.ctx)
	all, err := eng.History(history.MaxRuns)
	if err != nil {
		return r.fail(err)
	}
	// Whether a run can be put back depends on the 放回原处 runs after it, so the whole history is read and the newest limit are shown.
	restorable := eng.Restorable(all, r.d.Now())
	runs := make([]HistoryRun, 0, min(len(all), *limit))
	for _, run := range all[:min(len(all), *limit)] {
		runs = append(runs, HistoryRun{Run: run, Title: kindTitle(jsonLang, run), Restorable: restorable[run.ID]})
	}
	if r.json {
		r.writeJSON(output{Runs: runs})
		return ExitOK
	}
	m := r.say()
	if len(runs) == 0 {
		fmt.Fprintln(r.stdout, m.NoRecords())
		return ExitOK
	}
	t := &table{}
	head := []string{m.ColumnRecord(), m.ColumnTime(), m.ColumnType(), m.ColumnSummary()}
	if r.d.CanRestore {
		head = append(head, m.ColumnRestore())
	}
	t.add(head...)
	for _, run := range runs {
		row := []string{run.ID, when(run.StartedAt), kindTitle(r.d.Language, run.Run), r.summaryText(run.Run)}
		if r.d.CanRestore {
			can := ""
			if run.Restorable {
				can = m.CanRestore()
			}
			row = append(row, can)
		}
		t.add(row...)
	}
	t.write(r.stdout)
	return ExitOK
}

// kindTitles are the history kinds' titles, as 操作历史 shows them.
var kindTitles = map[history.Kind]text{
	history.KindSmartScan:   locales.Messages.KindSmartScan,
	history.KindAuto:        locales.Messages.KindAuto,
	history.KindSystemJunk:  locales.Messages.SourceSystemJunk,
	history.KindDevJunk:     locales.Messages.SourceDevJunk,
	history.KindInstallers:  locales.Messages.SourceInstallers,
	history.KindUninstall:   locales.Messages.KindUninstall,
	history.KindSpace:       locales.Messages.KindSpace,
	history.KindMaintenance: locales.Messages.KindMaintenance,
	history.KindRestore:     locales.Messages.KindRestore,
}

// kindTitle is a run's title in lang: its kind's, an automatic run's rule label.
func kindTitle(lang string, run history.Run) string {
	if run.Kind == history.KindAuto && run.Rule != "" {
		if spec, ok := rules.Lookup(rules.ID(run.Rule)); ok {
			return engmsg.Render(lang, spec.Title)
		}
	}
	m := locales.In(lang)
	if t, ok := kindTitles[run.Kind]; ok {
		return t(m)
	}
	return m.KindOther()
}

// summaryText sums up a run in one line.
func (r *run) summaryText(run history.Run) string {
	m := r.say()
	if run.Kind == history.KindMaintenance {
		return m.MaintenanceSummary(len(run.Results))
	}
	s := run.Summary
	if s == nil {
		return ""
	}
	switch {
	case run.Kind == history.KindRestore:
		return m.RestoreSummary(s.Items, size(s.Trashed), s.Failed)
	case s.Freed > 0 && s.Trashed > 0:
		return m.SummaryFreedTrashed(size(s.Freed), size(s.Trashed), r.trash(), s.Items, s.Failed)
	case s.Freed > 0:
		return m.SummaryFreed(size(s.Freed), s.Items, s.Failed)
	case s.Trashed > 0:
		return m.SummaryTrashed(size(s.Trashed), r.trash(), s.Items, s.Failed)
	}
	return m.Summary(s.Items, s.Failed)
}

func (r *run) restore(args []string) int {
	fs := newFlags("restore")
	var yes bool
	fs.BoolVar(&yes, "yes", false, "")
	fs.BoolVar(&r.json, "json", r.json, "")
	pos, err := parse(fs, args)
	if code, stop := r.flagsDone(err); stop {
		return code
	}
	switch len(pos) {
	case 0:
		return r.usage(failure(locales.Messages.MissingRecord), r.command)
	case 1:
	default:
		return r.usage(extraArgument(pos[1]), r.command)
	}
	runID := pos[0]
	if !r.d.CanRestore {
		return r.fail(failure(func(m locales.Messages) string { return m.RestoreUnavailable(format.In(r.outLang()).Trash()) }))
	}
	eng, err := r.engine(nil)
	if err != nil {
		return r.fail(err)
	}
	eng.RecoverInterrupted(r.ctx)
	runs, err := eng.History(history.MaxRuns)
	if err != nil {
		return r.fail(err)
	}
	if !slices.ContainsFunc(runs, func(run history.Run) bool { return run.ID == runID }) {
		return r.fail(failure(func(m locales.Messages) string { return m.NoRecord(runID) }))
	}
	if !eng.Restorable(runs, r.d.Now())[runID] {
		return r.fail(failure(locales.Messages.RestoreExpired))
	}
	entry, err := eng.Entry(runID)
	if err != nil {
		return r.fail(failure(locales.Messages.RestoreExpired))
	}
	plan := RestorePlan{RunID: runID, Moves: []RestoreItem{}}
	for _, m := range entry.Moves {
		if m.Restored || m.Tried {
			continue
		}
		plan.Items++
		plan.Bytes += m.Size
		plan.Moves = append(plan.Moves, RestoreItem{Path: m.Path, Size: m.Size, Dir: m.Dir})
	}
	if plan.Items == 0 {
		return r.fail(failure(locales.Messages.RestoreExpired))
	}
	// --yes acts on what the preview lists: the moves neither put back nor tried by an earlier 放回原处 (undo.Ledger.Restore skips the same).
	if yes {
		return r.putBack(eng, runID)
	}
	m := r.say()
	if r.json {
		r.writeJSON(output{Restore: &plan})
	} else {
		fmt.Fprintln(r.stdout, m.RestorePlan(plan.Items, size(plan.Bytes)))
		t := &table{right: map[int]bool{0: true}}
		for i, m := range plan.Moves {
			if i == listLimit {
				break
			}
			t.add("  "+size(m.Size), r.short(m.Path))
		}
		t.write(r.stdout)
		if n := len(plan.Moves) - listLimit; n > 0 {
			fmt.Fprintf(r.stdout, "  %s\n", m.More(n))
		}
	}
	r.note(m.NotRestored())
	return ExitOK
}

// putBack runs restore --yes.
func (r *run) putBack(eng Engine, runID string) int {
	out, err := eng.Restore(r.ctx, runID)
	if err != nil {
		return r.fail(err)
	}
	if out.NotRecorded {
		defer r.note(engmsg.Render(r.d.Language, app.NotRecordedText))
	}
	if r.json {
		r.writeJSON(output{Restored: &out})
		return r.done(out.Failed > 0)
	}
	m := r.say()
	if out.Failed == 0 {
		fmt.Fprintln(r.stdout, m.Restored(out.Restored, size(out.Bytes)))
	} else {
		fmt.Fprintln(r.stdout, m.RestoredPartly(out.Restored, out.Failed))
		for _, reason := range out.Reasons {
			fmt.Fprintf(r.stdout, "  %s\n", engmsg.Render(r.d.Language, reason))
		}
	}
	if out.RunID != "" {
		fmt.Fprintln(r.stdout, m.Recorded(out.RunID))
	}
	return r.done(out.Failed > 0)
}

func (r *run) version(args []string) int {
	fs := newFlags("version")
	fs.BoolVar(&r.json, "json", r.json, "")
	pos, err := parse(fs, args)
	if code, stop := r.flagsDone(err); stop {
		return code
	}
	if code, stop := r.noArgs(pos); stop {
		return code
	}
	if r.json {
		r.writeJSON(output{App: &versionInfo{Version: r.d.Version, Development: r.d.Version == ""}})
		return ExitOK
	}
	if r.d.Version == "" {
		fmt.Fprintln(r.stdout, r.say().Development())
	} else {
		fmt.Fprintln(r.stdout, "Spruce "+r.d.Version)
	}
	return ExitOK
}
