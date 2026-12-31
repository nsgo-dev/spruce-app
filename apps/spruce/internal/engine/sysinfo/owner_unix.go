//go:build darwin || linux

package sysinfo

import (
	"os/user"
	"strconv"
	"sync"
)

// userNames caches account names by user ID: a lookup asks the directory service, and every process needs one in every sample.
var userNames sync.Map

// userName is the account name of uid, or the number itself when no account has it.
func userName(uid uint32) string {
	if name, ok := userNames.Load(uid); ok {
		return name.(string)
	}
	name := strconv.FormatUint(uint64(uid), 10)
	if u, err := user.LookupId(name); err == nil {
		name = u.Username
	}
	userNames.Store(uid, name)
	return name
}
