// Package sysinfo samples the machine for the 健康监测 dashboard: CPU (total, per core, load average on macOS and Linux), memory (with swap, paging on macOS and Linux and, on macOS, the kernel's memory pressure), the GPU, the system volume's usage, disk and network throughput and totals, the battery and adapter, running processes and their number, and static facts about the system. It only reads: it never changes a setting or touches a process.
//
// It is separate from package health, which watches for one process keeping the CPU busy for minutes and runs for as long as the app does. Sampling runs while a page, a menu bar item or the figures beside every page listen, and reads no more than they need together.
//
// # API
//
//	// New returns a Sampler over src with cfg (validated with cfg.Validate). It takes no samples until the first Subscribe.
//	func New(cfg Config, src Source, log *slog.Logger) (*Sampler, error)
//
//	// NewSource returns the gopsutil-backed Source of this platform; on macOS runner runs ioreg for the battery.
//	func NewSource(runner execx.Runner) Source
//
//	// Subscribe starts sampling if nothing else listens and returns the samples kept from the last Config.History intervals (oldest first), a channel of every later sample and a function that unsubscribes; sampling stops when the last subscriber leaves, and the history stays for the next one.
//	func (s *Sampler) Subscribe() (history []Vitals, samples <-chan Vitals, unsubscribe func())
//
//	// Watch does the same through a callback until ctx is done or send fails. WatchMetrics asks at every sample which details its consumer needs, and WatchLight needs none, for figures that show all the time; both start no helper process of their own apart from the battery's.
//	func (s *Sampler) Watch(ctx context.Context, send func(Vitals) error)
//	func (s *Sampler) WatchMetrics(ctx context.Context, detail func() Detail, send func(Vitals) error)
//	func (s *Sampler) WatchLight(ctx context.Context, send func(Vitals) error)
//
//	// Alerts lets the alert monitor of package health use the process readings a page paid for. Without one it lists the processes itself, through the sampler's source on macOS and fallback elsewhere.
//	func (s *Sampler) Alerts(fallback health.ProcessSource) health.ProcessSource
//
//	// Points returns the figures of the last hour's samples for charts (oldest first); PointOf and AppendPoint continue them with live samples.
//	func (s *Sampler) Points() []Point
//	func PointOf(v Vitals) Point
//	func AppendPoint(points []Point, next ...Point) []Point
//
//	// Info returns the static facts (OS, kernel, host name, model, architecture, CPU model, cores, memory, boot time), read once and then cached.
//	func (s *Sampler) Info(ctx context.Context) SystemInfo
//
// # Details and charts
//
// The processes, the sensors and, where it takes a helper process, the GPU cost more than the rest, so a sample holds them only when someone listening needs them. Vitals.Skipped names what nobody asked for; a view must not call that a failure. Subscribe and Watch never hand out such a sample. A page that joins a run between two samples gets its next sample with process rates, as the sampler reads a baseline for them at once; when that leaves less than a fifth of a second the first sample says MeasuringRates instead. Every sample leaves a point, whatever it skipped, so a chart drawn from Points is continuous across pages, except for the series of skipped details (CPU temperature, the watts of the processes, the GPU). Their Has flag is false there: draw a gap, not a zero. Points survive stops of sampling and are dropped an hour later; the two minutes of samples that Subscribe returns are kept apart because a process table for every sample of an hour would take hundreds of megabytes.
//
// # Units and conventions
//
// Throughput is in bytes per second, averaged between two consecutive samples; counters that went backwards (an interface reset, a disk ejected) count as no traffic rather than a negative rate. What goes through a VPN or a virtual machine's bridge is counted by that interface and again by the one that carries it, so the machine's sum takes the real interfaces only. The totals since the system started are sums of the same counters, so what a disk or interface counted is gone from them once it is. Battery capacity is in mAh or mWh, whichever the battery counts, never converted. CPU percent of the whole machine is 0 to 100. Per-process CPU percent is the share of ONE logical CPU, as in package health and Activity Monitor (a process busy on two cores is 200); Windows Task Manager divides by the number of logical CPUs instead, and the page says so.
//
// # Errors
//
// Every metric is read independently: one that fails is nil in that sample (the page shows 无法读取 for it) and the others are unaffected. A metric that starts failing is logged once, not on every sample. A process the system does not describe to this user keeps its name, owner and parent, and its other figures are unknown, not 0. The battery is read every Config.BatteryEvery beside the samples, which never wait for it: they hold its last reading, and none until the first has answered; static facts are read once.
//
// # Platform notes
//
// macOS: the system volume is the Data volume (/System/Volumes/Data), whose free space is the APFS container's, so used is total minus free as Finder shows it. Disk throughput sums the physical disks (gopsutil reads IOBlockStorageDriver statistics, which APFS volumes on top of them do not repeat) without mounted disk images, whose traffic the disk below counts. CPU time, memory and threads are known for this user's processes only, as proc_pidinfo tells no more without elevation; the numbers of processes and threads cover the whole system. The GPU, the disks and the model name come from the I/O Registry and the interfaces from the net.link sysctls, in process. The battery comes from `ioreg -rn AppleSmartBattery -a`; on Apple Silicon CurrentCapacity and MaxCapacity are percentages and the capacities in mAh are AppleRawMaxCapacity and DesignCapacity, which recent macOS versions keep under BatteryData instead of at the top level. The serial number stands beside these properties and is never read out.
//
// Windows: the system volume is %SystemDrive%. There is no load average or memory pressure. The battery comes from the battery driver (github.com/distatus/battery) and its cycle count, when the firmware reports one, from WMI (root\WMI BatteryCycleCount); it tells neither temperature nor adapter. Page rates are missing, and the owner is known only for processes this user may open. The model is the BIOS manufacturer and product name from the registry.
//
// Linux: disk throughput sums the disks and not the partitions and volumes on them. Paging counts swap only. The battery reports charge or energy depending on the machine.
package sysinfo
