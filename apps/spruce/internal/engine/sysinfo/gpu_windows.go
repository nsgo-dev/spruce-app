package sysinfo

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/msg"
)

// The performance counter library, which Task Manager's numbers come from too. WMI has the same counters, but hands over each of the thousand or so instances as a COM object, which takes longer than a sample may.
var (
	pdh                  = windows.NewLazySystemDLL("pdh.dll")
	pdhOpenQuery         = pdh.NewProc("PdhOpenQueryW")
	pdhAddEnglishCounter = pdh.NewProc("PdhAddEnglishCounterW")
	pdhCollectQueryData  = pdh.NewProc("PdhCollectQueryData")
	pdhCounterArray      = pdh.NewProc("PdhGetFormattedCounterArrayW")
	pdhCloseQuery        = pdh.NewProc("PdhCloseQuery")
)

// From pdh.h and pdhmsg.h.
const (
	pdhFormatDouble   = 0x200
	pdhFormatNoCap100 = 0x8000
	pdhValidData      = 0
	pdhNewData        = 1

	pdhMoreData    pdhError = 0x800007d2
	pdhNoData      pdhError = 0x800007d5
	pdhNoObject    pdhError = 0xc0000bb8
	pdhNoCounter   pdhError = 0xc0000bb9
	pdhInvalidData pdhError = 0xc0000bc6
)

type pdhError uint32

func (e pdhError) Error() string { return fmt.Sprintf("sysinfo: performance counters: %#x", uint32(e)) }

// pdhCall reports what a function of the library returned.
func pdhCall(p *windows.LazyProc, args ...uintptr) error {
	if r, _, _ := p.Call(args...); r != 0 {
		return pdhError(r)
	}
	return nil
}

// pdhItem is pdh.h's PDH_FMT_COUNTERVALUE_ITEM_W with its double.
type pdhItem struct {
	name   *uint16
	status uint32
	value  float64
}

// gpuQuery keeps the counters open, since a utilization is the time spent between two collections.
type gpuQuery struct {
	mu                        sync.Mutex
	query                     uintptr
	engines, dedicated, share uintptr
	collected                 time.Time
	// absent is set on a computer whose graphics driver has no such counters, as in a virtual machine.
	absent bool
}

var gpu gpuQuery

const (
	// gpuStale is how old the last collection may be before the use since then says nothing about now.
	gpuStale = 10 * time.Second
	// gpuBaseline is how long a first reading measures.
	gpuBaseline = 200 * time.Millisecond
)

// readGPU sums what the processes use of each hardware engine and takes the busiest engine for the overall use, as Task Manager does. It is nil without an error on a computer that does not count this.
func readGPU(ctx context.Context, _ execx.Runner, _ *Readings) (*GPUStats, error) {
	g, err := gpu.read(ctx)
	if errors.Is(err, pdhNoData) || errors.Is(err, pdhInvalidData) {
		return nil, nil
	}
	return g, err
}

func (q *gpuQuery) read(ctx context.Context) (*GPUStats, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.absent {
		return nil, nil
	}
	if err := q.open(); errors.Is(err, pdhNoObject) || errors.Is(err, pdhNoCounter) {
		q.absent = true
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if time.Since(q.collected) > gpuStale {
		if err := q.collect(); err != nil {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(gpuBaseline):
		}
	}
	if err := q.collect(); err != nil {
		return nil, err
	}
	engines, err := counterValues(q.engines)
	if err != nil {
		return nil, err
	}
	g := gpuUse(engines)
	if g == nil {
		return nil, pdhNoData
	}
	g.Model = gpuModel()
	for counter, total := range map[uintptr]*uint64{q.dedicated: &g.MemoryInUse, q.share: &g.SharedMemory} {
		adapters, err := counterValues(counter)
		if err != nil {
			continue
		}
		for _, a := range adapters {
			*total += uint64(max(a.value, 0))
		}
	}
	return g, nil
}

// open adds the counters once.
func (q *gpuQuery) open() error {
	if q.query != 0 {
		return nil
	}
	if err := pdh.Load(); err != nil {
		return err
	}
	var query uintptr
	if err := pdhCall(pdhOpenQuery, 0, 0, uintptr(unsafe.Pointer(&query))); err != nil {
		return err
	}
	for path, counter := range map[string]*uintptr{
		`\GPU Engine(*)\Utilization Percentage`:  &q.engines,
		`\GPU Adapter Memory(*)\Dedicated Usage`: &q.dedicated,
		`\GPU Adapter Memory(*)\Shared Usage`:    &q.share,
	} {
		name, err := windows.UTF16PtrFromString(path)
		if err == nil {
			err = pdhCall(pdhAddEnglishCounter, query, uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(counter)))
		}
		if err != nil {
			_ = pdhCall(pdhCloseQuery, query)
			return err
		}
	}
	q.query = query
	return nil
}

func (q *gpuQuery) collect() error {
	if err := pdhCall(pdhCollectQueryData, q.query); err != nil {
		return err
	}
	q.collected = time.Now()
	return nil
}

// gpuModel names the graphics card, and is empty with several: the use is that of whichever is busiest, so no single name fits.
var gpuModel = sync.OnceValue(func() string {
	const class = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, class, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return ""
	}
	defer k.Close()
	adapters, _ := k.ReadSubKeyNames(-1)
	var cards []string
	for _, adapter := range adapters {
		a, err := registry.OpenKey(k, adapter, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, _ := a.GetStringValue("DriverDesc")
		device, _, _ := a.GetStringValue("MatchingDeviceId")
		a.Close()
		// Remote desktops and virtual screens have an adapter too, on no hardware bus.
		if name = strings.TrimSpace(name); name != "" && hardwareBus(device) && !slices.Contains(cards, name) {
			cards = append(cards, name)
		}
	}
	if len(cards) != 1 {
		return ""
	}
	return cards[0]
})

func hardwareBus(device string) bool {
	bus, _, _ := strings.Cut(strings.ToUpper(device), `\`)
	// The graphics of a Snapdragon are on the firmware's list of devices.
	return bus == "PCI" || bus == "ACPI"
}

type counterValue struct {
	instance string
	value    float64
}

// counterValues reads what every instance of a counter was at the last collection, without those that had no earlier one to compare with.
func counterValues(counter uintptr) ([]counterValue, error) {
	var buffer []pdhItem
	for {
		var count uint32
		size := uint32(len(buffer)) * uint32(unsafe.Sizeof(pdhItem{}))
		err := pdhCall(pdhCounterArray, counter, pdhFormatDouble|pdhFormatNoCap100, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(unsafe.SliceData(buffer))))
		if errors.Is(err, pdhMoreData) {
			// The names follow the items in the same buffer, so the size is in bytes and no multiple of an item's.
			buffer = make([]pdhItem, size/uint32(unsafe.Sizeof(pdhItem{}))+1)
			continue
		}
		if err != nil {
			return nil, err
		}
		out := make([]counterValue, 0, count)
		for _, item := range buffer[:count] {
			if item.status == pdhValidData || item.status == pdhNewData {
				out = append(out, counterValue{windows.UTF16PtrToString(item.name), item.value})
			}
		}
		return out, nil
	}
}

// gpuUse adds up the instances, one per process and engine and named like pid_1234_luid_0x0_0xd3a1_phys_0_eng_0_engtype_3D. It is nil when there are none.
func gpuUse(instances []counterValue) *GPUStats {
	engines := map[string]float64{}
	for _, c := range instances {
		if _, engine, ok := strings.Cut(c.instance, "_luid_"); ok {
			engines[engine] += c.value
		}
	}
	if len(engines) == 0 {
		return nil
	}
	g := &GPUStats{}
	byType := map[string]float64{}
	for id, v := range engines {
		_, name, ok := strings.Cut(id, "engtype_")
		if !ok {
			name = id
		}
		byType[name] = max(byType[name], clampPercent(v))
		g.UtilizationPercent = max(g.UtilizationPercent, clampPercent(v))
	}
	for name, v := range byType {
		g.Engines = append(g.Engines, EngineUsage{msg.Raw(name), v})
	}
	slices.SortFunc(g.Engines, func(a, b EngineUsage) int { return strings.Compare(a.Name.Text, b.Name.Text) })
	return g
}
