package sysinfo

import (
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"howett.net/plist"
)

// Constants of IOKitLib.h, IOKitKeys.h, CFString.h and CFPropertyList.h.
const (
	registrySearchParents = 1 | 2 // kIORegistryIterateRecursively | kIORegistryIterateParents
	cfStringUTF8          = 0x08000100
	cfPlistBinary         = 200
)

// ioRegistry reads properties of the I/O Registry in process. ioreg prints the same ones, but starting it for every sample costs more CPU than everything else a light sample reads.
type ioRegistry struct {
	matching       func(class string) uintptr
	matchingBSD    func(port, options uint32, name string) uintptr
	services       func(port uint32, matching uintptr, iterator *uint32) int32
	service        func(port uint32, matching uintptr) uint32
	fromPath       func(port uint32, path string) uint32
	next           func(iterator uint32) uint32
	release        func(object uint32) int32
	createProperty func(entry uint32, key, allocator uintptr, options uint32) uintptr
	searchProperty func(entry uint32, plane string, key, allocator uintptr, options uint32) uintptr

	cfString  func(allocator uintptr, s string, encoding uint32) uintptr
	cfRelease func(object uintptr)
	cfEncode  func(allocator, object uintptr, format int64, options uint64, err uintptr) uintptr
	cfLength  func(data uintptr) int64
	cfBytes   func(data uintptr) unsafe.Pointer
}

// loadIORegistry keeps the two libraries open for the life of the process.
var loadIORegistry = sync.OnceValues(func() (*ioRegistry, error) {
	iokit, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("sysinfo: load IOKit: %w", err)
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, fmt.Errorf("sysinfo: load CoreFoundation: %w", err)
	}
	r := &ioRegistry{}
	purego.RegisterLibFunc(&r.matching, iokit, "IOServiceMatching")
	purego.RegisterLibFunc(&r.matchingBSD, iokit, "IOBSDNameMatching")
	purego.RegisterLibFunc(&r.services, iokit, "IOServiceGetMatchingServices")
	purego.RegisterLibFunc(&r.service, iokit, "IOServiceGetMatchingService")
	purego.RegisterLibFunc(&r.fromPath, iokit, "IORegistryEntryFromPath")
	purego.RegisterLibFunc(&r.next, iokit, "IOIteratorNext")
	purego.RegisterLibFunc(&r.release, iokit, "IOObjectRelease")
	purego.RegisterLibFunc(&r.createProperty, iokit, "IORegistryEntryCreateCFProperty")
	purego.RegisterLibFunc(&r.searchProperty, iokit, "IORegistryEntrySearchCFProperty")
	purego.RegisterLibFunc(&r.cfString, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&r.cfRelease, cf, "CFRelease")
	purego.RegisterLibFunc(&r.cfEncode, cf, "CFPropertyListCreateData")
	purego.RegisterLibFunc(&r.cfLength, cf, "CFDataGetLength")
	purego.RegisterLibFunc(&r.cfBytes, cf, "CFDataGetBytePtr")
	return r, nil
})

// list returns the named properties of every service of class, leaving out the ones a service lacks.
func (r *ioRegistry) list(class string, keys ...string) ([]map[string]any, error) {
	var iterator uint32
	// IOServiceGetMatchingServices releases the matching dictionary.
	if status := r.services(0, r.matching(class), &iterator); status != 0 {
		return nil, fmt.Errorf("sysinfo: IOServiceGetMatchingServices %s: %#x", class, uint32(status))
	}
	defer r.release(iterator)
	var out []map[string]any
	for entry := r.next(iterator); entry != 0; entry = r.next(iterator) {
		props := make(map[string]any, len(keys))
		for _, key := range keys {
			if v := r.property(entry, key, false); v != nil {
				props[key] = v
			}
		}
		r.release(entry)
		out = append(out, props)
	}
	return out, nil
}

// property reads one property of entry, from its parents in the service plane too when parents is set, as the plist package decodes it. It is nil when there is none.
func (r *ioRegistry) property(entry uint32, name string, parents bool) any {
	key := r.cfString(0, name, cfStringUTF8)
	if key == 0 {
		return nil
	}
	defer r.cfRelease(key)
	var value uintptr
	if parents {
		value = r.searchProperty(entry, "IOService", key, 0, registrySearchParents)
	} else {
		value = r.createProperty(entry, key, 0, 0)
	}
	if value == 0 {
		return nil
	}
	defer r.cfRelease(value)
	data := r.cfEncode(0, value, cfPlistBinary, 0, 0)
	if data == 0 {
		return nil
	}
	defer r.cfRelease(data)
	var out any
	if _, err := plist.Unmarshal(unsafe.Slice((*byte)(r.cfBytes(data)), r.cfLength(data)), &out); err != nil {
		return nil
	}
	return out
}

// productName is Apple's name of this Mac, e.g. "MacBook Air (13-inch, M3, 2024)", which the device tree holds on Apple Silicon only; "" elsewhere.
func productName() string {
	r, err := loadIORegistry()
	if err != nil {
		return ""
	}
	entry := r.fromPath(0, "IODeviceTree:/product")
	if entry == 0 {
		return ""
	}
	defer r.release(entry)
	name, _ := r.property(entry, "product-name", false).([]byte)
	return strings.TrimSpace(strings.TrimRight(string(name), "\x00"))
}

// onDiskImage tells whether the BSD disk device (e.g. "disk6s1") comes from a file rather than from hardware.
func onDiskImage(device string) bool {
	r, err := loadIORegistry()
	if err != nil {
		return false
	}
	// IOServiceGetMatchingService releases the matching dictionary.
	entry := r.service(0, r.matchingBSD(0, 0, device))
	if entry == 0 {
		return false
	}
	defer r.release(entry)
	protocol, _ := r.property(entry, "Protocol Characteristics", true).(map[string]any)
	return protocol["Physical Interconnect Location"] == "File"
}
