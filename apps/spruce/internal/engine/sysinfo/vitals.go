package sysinfo

import "time"

// Vitals is one sample of the machine. A nil metric could not be read for this sample; the others do not depend on it.
type Vitals struct {
	// Skipped names the details nobody asked for, so their metrics (Processes, Sensors, GPU) are nil without having failed. A GPU that can be read without a helper process is there anyway and not named.
	Skipped Detail `json:"-"`
	// MeasuringRates marks a process list without CPU and disk rates, as its first reading has nothing to compare with.
	MeasuringRates bool `json:"-"`
	// Counts is how many processes and threads run; nil when it could not be read.
	Counts     *Counts
	Sensors    []Sensor
	Interfaces []Interface
	At         time.Time    `json:"at"`
	CPU        *CPUStats    `json:"cpu"`
	Memory     *MemoryStats `json:"memory"`
	// Disk is the system volume.
	Disk   *DiskUsage `json:"disk"`
	DiskIO *DiskIO    `json:"diskIo"`
	// DiskTotals is what the disks attached now have read and written since the system started, or since they were attached; nil when DiskIO's counters could not be read.
	DiskTotals *DiskCount
	// Network sums the interfaces of the machine: not loopback, and not the tunnels and bridges (VirtualInterface) whose traffic a real interface carries as well, unless only they moved anything.
	Network *NetworkIO `json:"network"`
	// NetworkTotals is what the interfaces Network sums have received and sent since the system started, or since they came up.
	NetworkTotals *NetCount
	// Battery is nil when it could not be read, or BatteryPending; Present is false on a machine without one.
	Battery *BatteryStats `json:"battery"`
	// BatteryPending marks a sample taken before the battery answered for the first time.
	BatteryPending bool          `json:"-"`
	GPU            *GPUStats     `json:"gpu,omitempty"`
	Processes      *ProcessLists `json:"processes"`
}

// Counts is how many processes and threads the system runs, including the ones it does not describe to this user, so Processes can be more than the length of ProcessLists.All.
type Counts struct {
	Processes int
	// Threads is 0 when unknown.
	Threads int
}

// GPUDevice holds what the driver of a graphics card counts beside its use. It stays out of the CLI's output. A missing counter differs from an idle one.
type GPUDevice struct {
	Temperature, Power, FanRPM, CoreMHz, MemoryMHz *float64
	FreeVRAM                                       *uint64
}

// GPUStats is the active GPU's utilization and memory figures where the OS reports them.
type GPUStats struct {
	Device       *GPUDevice `json:"-"`
	SharedMemory uint64
	Engines      []EngineUsage
	// Cores is the number of GPU cores on Apple Silicon; 0 elsewhere.
	Cores              int
	Model              string  `json:"model,omitempty"`
	UtilizationPercent float64 `json:"utilizationPercent"`
	RendererPercent    float64 `json:"rendererPercent,omitempty"`
	TilerPercent       float64 `json:"tilerPercent,omitempty"`
	MemoryInUse        uint64  `json:"memoryInUse,omitempty"`
	MemoryAllocated    uint64  `json:"memoryAllocated,omitempty"`
}

// CPUStats is the CPU use since the previous sample.
type CPUStats struct {
	// Percent is the whole machine's use, 0 to 100.
	Percent float64 `json:"percent"`
	// UserPercent and SystemPercent break Percent into user-space and kernel time, 0 to 100.
	UserPercent   float64 `json:"userPercent,omitempty"`
	SystemPercent float64 `json:"systemPercent,omitempty"`
	// PerCore is each logical CPU's use, 0 to 100, in the system's order.
	PerCore []float64 `json:"perCore"`
	// Load is the load average; absent on Windows.
	Load *LoadAverage `json:"load,omitempty"`
}

// LoadAverage is the number of runnable threads averaged over 1, 5 and 15 minutes.
type LoadAverage struct {
	One     float64 `json:"one"`
	Five    float64 `json:"five"`
	Fifteen float64 `json:"fifteen"`
}

// MemoryStats is the physical memory and swap in use.
type MemoryStats struct {
	StallPercent *float64
	// PageInsPerSec and PageOutsPerSec are the pages read back from disk and written out to make room since the previous sample. macOS counts pages of mapped files as well as swap (vm_stat's Pageins and Pageouts), Linux swap only; nil on Windows and without a previous sample.
	PageInsPerSec, PageOutsPerSec *float64
	// PressurePercent is 100 minus kern.memorystatus_level, the share of memory macOS says it could still hand out (what memory_pressure prints as the system-wide free percentage). It is not the graph of Activity Monitor, whose formula Apple does not publish; Pressure is the level the kernel acts on. nil elsewhere.
	PressurePercent *float64
	Total           uint64 `json:"total"`
	// Used is what the system counts as used physical memory.
	Used    uint64  `json:"used"`
	Percent float64 `json:"percent"`
	// Available is memory available without swapping.
	Available uint64 `json:"available,omitempty"`
	// App, Wired, Compressed and Cached break physical memory into Activity Monitor's buckets where the OS reports them.
	App        uint64 `json:"app,omitempty"`
	Wired      uint64 `json:"wired,omitempty"`
	Compressed uint64 `json:"compressed,omitempty"`
	Cached     uint64 `json:"cached,omitempty"`
	// Swap is the swap files on macOS and the page file on Windows; nil when it could not be read.
	Swap *SwapStats `json:"swap"`
	// Pressure is the kernel's memory pressure level; only macOS reports one.
	Pressure MemoryPressure `json:"pressure,omitempty"`
}

// SwapStats is the swap space in use.
type SwapStats struct {
	Total uint64 `json:"total"`
	Used  uint64 `json:"used"`
}

// MemoryPressure is the kernel's memory pressure level (kern.memorystatus_vm_pressure_level), as Activity Monitor's memory pressure graph colours it.
type MemoryPressure string

const (
	PressureNormal   MemoryPressure = "normal"
	PressureWarning  MemoryPressure = "warning"
	PressureCritical MemoryPressure = "critical"
)

// DiskUsage is the system volume's space.
type DiskUsage struct {
	Total uint64 `json:"total"`
	// Used is Total minus Free, which on macOS includes the other volumes sharing the APFS container, as Finder counts it.
	Used uint64 `json:"used"`
	// Free is the space available to the user.
	Free uint64 `json:"free"`
}

// DiskIO is the throughput of every physical disk together since the previous sample, in bytes per second.
type DiskIO struct {
	ReadPerSec  float64 `json:"readPerSec"`
	WritePerSec float64 `json:"writePerSec"`
}

// NetworkIO is the throughput of an interface, a process or the whole machine since the previous sample, in bytes per second.
type NetworkIO struct {
	UploadPerSec   float64 `json:"uploadPerSec"`
	DownloadPerSec float64 `json:"downloadPerSec"`
}

// BatteryState is what the battery is doing.
type BatteryState string

const (
	BatteryCharging    BatteryState = "charging"
	BatteryDischarging BatteryState = "discharging"
	BatteryFull        BatteryState = "full"
	// BatteryNotCharging is on external power without charging, e.g. held at 80 % by optimized charging.
	BatteryNotCharging BatteryState = "notCharging"
	BatteryUnknown     BatteryState = "unknown"
)

// BatteryStats is the internal battery (all of them together on a machine with several).
type BatteryStats struct {
	PowerWatts, SystemWatts *float64
	// LoadWatts is what the whole machine uses, whether it comes from the adapter or the battery, without what charges the battery. Only macOS reports it.
	LoadWatts *float64
	// AdapterWatts and AdapterName describe the power adapter in use as macOS names it, e.g. 94 and "96W USB-C Power Adapter"; nil and "" on battery power and elsewhere.
	AdapterWatts *float64
	AdapterName  string
	// Celsius is the battery's temperature, from the battery itself or its sensor; nil when unknown, on Windows, and on Macs that report it only as a sensor in a light sample.
	Celsius *float64
	// FullChargeMAh and DesignMAh are the capacity of a full charge now and when new, in mAh, where the battery counts charge: macOS and some Linux machines. Windows and other Linux machines count energy instead, in FullChargeMWh and DesignMWh; the two do not convert without a voltage, so a battery fills one pair and leaves the other nil.
	FullChargeMAh, DesignMAh *int
	FullChargeMWh, DesignMWh *int
	Present                  bool `json:"present"`
	// Percent is the charge, 0 to 100.
	Percent float64      `json:"percent"`
	State   BatteryState `json:"state"`
	// MinutesRemaining is the system's estimate until empty while discharging or until full while charging; nil while unknown (still calculating, or on external power without charging).
	MinutesRemaining *int `json:"minutesRemaining,omitempty"`
	// CycleCount is nil when the battery does not report it.
	CycleCount *int `json:"cycleCount,omitempty"`
	// HealthPercent is the full charge capacity as a percent of the design capacity; nil when either is unknown.
	HealthPercent *float64 `json:"healthPercent,omitempty"`
}

// ProcessLists retains the process table and two bounded rankings.
type ProcessLists struct {
	All []ProcessUsage
	// TopCPU is most CPU first; processes first seen in this sample have no CPU figure yet and are not in it.
	TopCPU []ProcessUsage `json:"topCpu"`
	// TopMemory is most memory first.
	TopMemory []ProcessUsage `json:"topMemory"`
}

// ProcessUsage describes a process over the latest sampling interval.
type ProcessUsage struct {
	Created             int64
	Parent              int32
	Executable, Command string
	// Owner is the bundle of the app a helper outside every app works for, as a WebContent process does for Safari; "" when it is in an app itself, works for none or the system does not tell (only macOS does).
	Owner string `json:"-"`
	Disk  *DiskIO
	Watts *float64
	// CPUTime is the CPU time used since the process started; nil when unknown.
	CPUTime *time.Duration
	// Threads is 0 when unknown.
	Threads int
	// User is the account the process runs as, "" when unknown (Windows tells only for processes this user may open).
	User string
	// Mine is set when it runs as the current user.
	Mine bool
	PID  int32 `json:"pid"`
	// Name is the display name package health uses for alerts, e.g. "Google Chrome" for its helpers on macOS.
	Name string `json:"name"`
	// CPUPercent is the share of one logical CPU since the previous sample (a process busy on two cores is 200); nil when unknown.
	CPUPercent *float64 `json:"cpuPercent"`
	// Memory is the resident set (RSS) on macOS and the working set on Windows, in bytes; nil when unknown.
	Memory *uint64 `json:"memory"`
}

// SystemInfo is what does not change while the app runs. Fields that could not be read are empty.
type SystemInfo struct {
	// TotalMemory is the physical memory in bytes.
	TotalMemory uint64
	// Architecture is the machine's own, "arm64" or "x86_64", also when the app runs translated.
	Architecture string
	// KernelVersion is e.g. "25.1.0" on macOS (Darwin's version) or "10.0.26100.2314" on Windows.
	KernelVersion string
	HostName      string
	// ModelName is the name the maker gives the model, e.g. "MacBook Air (13-inch, M3, 2024)" on Apple Silicon. Intel Macs do not hold one; elsewhere it is Model.
	ModelName string
	// OSName is e.g. "macOS" or "Windows 11 Pro".
	OSName string `json:"osName"`
	// OSVersion is e.g. "26.1" on macOS or "24H2" on Windows.
	OSVersion string `json:"osVersion"`
	// OSBuild is e.g. "25B78" on macOS or "26100.2314" on Windows.
	OSBuild string `json:"osBuild"`
	// Model is the hardware model: the identifier on macOS (hw.model, e.g. "Mac16,8"), the BIOS manufacturer and product name on Windows.
	Model    string `json:"model"`
	CPUModel string `json:"cpuModel"`
	// PhysicalCores and LogicalCores are 0 when unknown.
	PhysicalCores int `json:"physicalCores"`
	LogicalCores  int `json:"logicalCores"`
	// PerformanceCores and EfficiencyCores split PhysicalCores on Apple Silicon; 0 elsewhere.
	PerformanceCores int `json:"performanceCores,omitempty"`
	EfficiencyCores  int `json:"efficiencyCores,omitempty"`
	// BootTime is when the system started; absent when unknown.
	BootTime time.Time `json:"bootTime,omitzero"`
}
