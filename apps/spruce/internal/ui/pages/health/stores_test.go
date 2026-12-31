//go:build darwin || windows

package health

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/ui/store/storefake"
)

// provideStores gives a page the app's stores, empty.
func provideStores(t *testing.T, cx *core.Scope) {
	storefake.Provide(cx, storefake.New(t.TempDir()).Deps())
}
