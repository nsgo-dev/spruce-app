package health

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"spruce/apps/spruce/internal/engine/sysinfo"
	"spruce/apps/spruce/internal/ui/pages/health/locales"
)

// column is a column of the process table, or what an app is ranked by; its value is the column's key in the table.
type column string

const (
	colName    column = "name"
	colCPU     column = "cpu"
	colMemory  column = "memory"
	colRead    column = "read"
	colWrite   column = "write"
	colDisk    column = "disk"
	colNetwork column = "network"
	colDown    column = "down"
	colUp      column = "up"
	colEnergy  column = "energy"
	colThreads column = "threads"
	colTime    column = "time"
	colPID     column = "pid"
	colUser    column = "user"
)

// title is what a ranking by the column writes over it.
func (c column) title(m locales.Messages) string {
	switch c {
	case colMemory:
		return m.MemoryColumn()
	case colRead:
		return m.ColumnRead()
	case colWrite:
		return m.ColumnWrite()
	case colEnergy:
		return m.ColumnPower()
	case colNetwork:
		return m.CardNetwork()
	case colDown:
		return m.Download()
	case colUp:
		return m.Upload()
	}
	return m.ColumnOneCore()
}

// processRow is a row of the table: a process, or an app with what its processes use together. An app has no PID and no start, so nothing can take it for a process to quit.
type processRow struct {
	sysinfo.ProcessUsage
	Key   string
	Title string
	// Net is the traffic, nil when unknown.
	Net *sysinfo.NetworkIO
	// Count is how many processes an app's row stands for, 0 on a process's.
	Count int
	// Under is a process shown under its app.
	Under bool
	// fold is Title as it sorts.
	fold string
}

// processKey tells processes apart, also ones that get the same PID one after the other.
func processKey(p sysinfo.ProcessUsage) string { return fmt.Sprintf("%d-%d", p.PID, p.Created) }

func appKey(name string) string { return "app-" + name }

func allProcesses(v *sysinfo.Vitals) []sysinfo.ProcessUsage {
	if v == nil || v.Processes == nil {
		return nil
	}
	return v.Processes.All
}

func sum[T uint64 | float64 | time.Duration](a, b *T) *T {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	v := *a + *b
	return &v
}

// together is what the processes of list use, with the name, program and user of the one that started the others; the zero value for none. Its PID, start and parent stay empty.
func together(list []sysinfo.ProcessUsage) sysinfo.ProcessUsage {
	if len(list) == 0 {
		return sysinfo.ProcessUsage{}
	}
	first := list[0]
	for _, p := range list[1:] {
		if p.Created < first.Created || p.Created == first.Created && p.PID < first.PID {
			first = p
		}
	}
	out := sysinfo.ProcessUsage{Name: first.Name, Command: first.Command, Executable: first.Executable, Owner: first.Owner, User: first.User, Mine: first.Mine}
	for _, p := range list {
		if p.Owner != out.Owner {
			out.Owner = ""
		}
		out.CPUPercent = sum(out.CPUPercent, p.CPUPercent)
		out.Memory = sum(out.Memory, p.Memory)
		out.Watts = sum(out.Watts, p.Watts)
		out.CPUTime = sum(out.CPUTime, p.CPUTime)
		out.Threads += p.Threads
		if p.Disk != nil {
			d := *p.Disk
			if out.Disk != nil {
				d.ReadPerSec += out.Disk.ReadPerSec
				d.WritePerSec += out.Disk.WritePerSec
			}
			out.Disk = &d
		}
		if p.User != out.User {
			out.User = ""
		}
	}
	return out
}

// matching are the processes of list the search finds by name, program or PID; query "" finds all.
func matching(list []sysinfo.ProcessUsage, query string) []sysinfo.ProcessUsage {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return list
	}
	var out []sysinfo.ProcessUsage
	for _, p := range list {
		if strings.Contains(strings.ToLower(p.Name+" "+p.Command+" "+p.Executable+" "+strconv.Itoa(int(p.PID))), q) {
			out = append(out, p)
		}
	}
	return out
}

// processOrder is the column the rows are sorted by and its direction.
type processOrder struct {
	by         column
	descending bool
}

// sortRows sorts rows; those whose value is unknown stay last in both directions, and equal ones go by name and PID, so a refresh does not shuffle them.
func sortRows(rows []processRow, o processOrder) {
	slices.SortFunc(rows, func(a, b processRow) int {
		c := 0
		switch o.by {
		case colName:
			c = strings.Compare(a.fold, b.fold)
		case colUser:
			if a.User == "" || b.User == "" {
				c = cmp.Compare(len(b.User), len(a.User))
				if c != 0 {
					return c
				}
			}
			c = strings.Compare(a.User, b.User)
		default:
			av, bv := rowValue(a, o.by), rowValue(b, o.by)
			if (av < 0) != (bv < 0) {
				return cmp.Compare(bv, av)
			}
			c = cmp.Compare(av, bv)
		}
		if o.descending {
			c = -c
		}
		return cmp.Or(c, strings.Compare(a.fold, b.fold), cmp.Compare(a.PID, b.PID))
	})
}

func newRow(p sysinfo.ProcessUsage, title, key string, net map[int32]sysinfo.NetworkIO) processRow {
	r := processRow{ProcessUsage: p, Title: title, Key: key, fold: strings.ToLower(title)}
	r.Net = trafficOf(net, p)
	return r
}

// trafficOf is what the processes of list send and receive together, nil when unknown.
func trafficOf(net map[int32]sysinfo.NetworkIO, list ...sysinfo.ProcessUsage) *sysinfo.NetworkIO {
	// The system lists only the processes that use the network.
	if len(net) == 0 || len(list) == 0 {
		return nil
	}
	var out sysinfo.NetworkIO
	for _, p := range list {
		n := net[p.PID]
		out.DownloadPerSec += n.DownloadPerSec
		out.UploadPerSec += n.UploadPerSec
	}
	return &out
}

// eachProcess is a row for every process of list, named after its command.
func eachProcess(list []sysinfo.ProcessUsage, net map[int32]sysinfo.NetworkIO, o processOrder) []processRow {
	rows := make([]processRow, len(list))
	for i, p := range list {
		rows[i] = newRow(p, cmp.Or(p.Command, p.Name), processKey(p), net)
	}
	sortRows(rows, o)
	return rows
}

// byApp is a row for every app of list, which its processes share the name of, with their rows after it while open says so. An app of a single process is that process.
func byApp(list []sysinfo.ProcessUsage, net map[int32]sysinfo.NetworkIO, open map[string]bool, o processOrder) []processRow {
	apps := map[string][]sysinfo.ProcessUsage{}
	var names []string
	for _, p := range list {
		if apps[p.Name] == nil {
			names = append(names, p.Name)
		}
		apps[p.Name] = append(apps[p.Name], p)
	}
	rows := make([]processRow, len(names))
	for i, name := range names {
		members := apps[name]
		if len(members) == 1 {
			rows[i] = newRow(members[0], name, processKey(members[0]), net)
			continue
		}
		r := newRow(together(members), name, appKey(name), net)
		// The app's row has no PID of its own to go by: 0 is the kernel's.
		r.Count, r.Net = len(members), trafficOf(net, members...)
		rows[i] = r
	}
	sortRows(rows, o)
	if len(open) == 0 {
		return rows
	}
	out := make([]processRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, r)
		if r.Count > 0 && open[r.Key] {
			for _, c := range eachProcess(apps[r.Name], net, o) {
				c.Under = true
				out = append(out, c)
			}
		}
	}
	return out
}

// rowValue is p's figure in a column of numbers, -1 when unknown.
func rowValue(p processRow, by column) float64 {
	switch by {
	case colCPU:
		if p.CPUPercent != nil {
			return *p.CPUPercent
		}
	case colMemory:
		if p.Memory != nil {
			return float64(*p.Memory)
		}
	case colRead:
		if p.Disk != nil {
			return p.Disk.ReadPerSec
		}
	case colWrite:
		if p.Disk != nil {
			return p.Disk.WritePerSec
		}
	case colDisk:
		if p.Disk != nil {
			return p.Disk.ReadPerSec + p.Disk.WritePerSec
		}
	case colNetwork:
		if p.Net != nil {
			return p.Net.DownloadPerSec + p.Net.UploadPerSec
		}
	case colDown:
		if p.Net != nil {
			return p.Net.DownloadPerSec
		}
	case colUp:
		if p.Net != nil {
			return p.Net.UploadPerSec
		}
	case colEnergy:
		if p.Watts != nil {
			return *p.Watts
		}
	case colThreads:
		if p.Threads > 0 {
			return float64(p.Threads)
		}
	case colTime:
		if p.CPUTime != nil {
			return p.CPUTime.Seconds()
		}
	case colPID:
		if p.Count == 0 {
			return float64(p.PID)
		}
	}
	return -1
}

// unknown is what a cell shows where the system tells nothing.
const unknown = "—"

// rowText is p's cell in a column of numbers, in the column's own unit.
func rowText(p processRow, by column) string {
	v := rowValue(p, by)
	switch {
	case by == colPID && v < 0:
		return ""
	case v < 0:
		return unknown
	}
	switch by {
	case colCPU:
		return strconv.FormatFloat(v, 'f', 1, 64)
	case colMemory:
		return FormatMemory(uint64(v))
	case colEnergy:
		return powerText(v)
	case colTime:
		return clockText(*p.CPUTime)
	case colThreads, colPID:
		return strconv.Itoa(int(v))
	}
	return rateText(v)
}

// rateText is a throughput, 0 without its unit so the busy rows stand out.
func rateText(v float64) string {
	if v < 1 {
		return "0"
	}
	return FormatRate(v)
}

// powerText is a power in mW, or in W from one watt.
func powerText(watts float64) string {
	switch mw := watts * 1000; {
	case mw < 0.5:
		return "0"
	case mw < 999.5:
		return strconv.FormatFloat(mw, 'f', 0, 64) + " mW"
	}
	return strconv.FormatFloat(watts, 'f', 2, 64) + " W"
}

// clockText is a time spent: 0:04.69, 18:01.25 and from an hour on 1:59:49.
func clockText(d time.Duration) string {
	h, m, s := int(d.Hours()), int(d.Minutes())%60, d.Seconds()
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, int(s)%60)
	}
	return fmt.Sprintf("%d:%05.2f", m, (d % time.Minute).Truncate(10*time.Millisecond).Seconds())
}
