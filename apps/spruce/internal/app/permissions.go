package app

import (
	"spruce/apps/spruce/internal/engine/maintenance"
	"spruce/apps/spruce/internal/host/fulldisk"
)

// Permissions reports system permissions, through internal/host/fulldisk. It implements maintenance.PermissionChecker for the engine.
type Permissions struct{}

var _ maintenance.PermissionChecker = Permissions{}

// FullDiskAccess reports whether the app has Full Disk Access (macOS), which the 优化应用数据库 task needs to reach Safari's and Mail's databases. Windows has no such permission: "notRequired". The error is always nil; the signature is maintenance.PermissionChecker's.
func (Permissions) FullDiskAccess() (maintenance.PermissionState, error) {
	return permissionState(fulldisk.Check()), nil
}

// permissionState maps fulldisk's answer to the engine's PermissionState.
func permissionState(st fulldisk.State) maintenance.PermissionState {
	switch st {
	case fulldisk.Granted:
		return maintenance.PermissionGranted
	case fulldisk.Denied:
		return maintenance.PermissionDenied
	case fulldisk.NotRequired:
		return maintenance.PermissionNotRequired
	}
	return maintenance.PermissionUnknown
}
