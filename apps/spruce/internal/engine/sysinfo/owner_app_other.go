//go:build !darwin

package sysinfo

import "context"

func ownerApp(context.Context, int32) string { return "" }
