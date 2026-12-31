package app

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/fsx"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/trash"
)

// Files is the controller for single files and the Trash, shared by every page.
type Files struct {
	runner execx.Runner
	bin    trash.Bin
	log    *slog.Logger
}

// NewFiles returns the service revealing through runner and measuring and emptying bin (trash.System() in the app).
func NewFiles(runner execx.Runner, bin trash.Bin, log *slog.Logger) *Files {
	return &Files{runner: runner, bin: bin, log: log}
}

// Reveal shows path selected in Finder or Explorer.
func (f *Files) Reveal(ctx context.Context, path string) error {
	if err := fsx.Reveal(ctx, f.runner, path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fail(msg.New("app.itemGone", nil))
		}
		f.log.Warn("reveal failed", "path", path, "err", err)
		return fail(msg.New("app.revealFailed", nil))
	}
	return nil
}

// TrashSize returns how much the Trash (Recycle Bin) holds.
func (f *Files) TrashSize(ctx context.Context) (trash.TrashUsage, error) {
	u, err := f.bin.Size(ctx)
	if err != nil {
		return trash.TrashUsage{}, f.trashError("measure trash", err)
	}
	return u, nil
}

// EmptyTrash deletes everything in the Trash for good and returns what it freed. It cannot be undone; the page confirms first.
func (f *Files) EmptyTrash(ctx context.Context) (trash.TrashUsage, error) {
	u, err := f.bin.Empty(ctx)
	if err != nil {
		return u, f.trashError("empty trash", err)
	}
	return u, nil
}

// OpenTrash shows the Recycle Bin in Explorer, where Windows restores items.
func (f *Files) OpenTrash(ctx context.Context) error {
	if err := trash.Open(ctx); err != nil {
		f.log.Warn("open trash", "err", err)
		return fail(msg.New("app.trashNotOpened", nil))
	}
	return nil
}

func (f *Files) trashError(op string, err error) error {
	f.log.Warn(op, "err", err)
	if errors.Is(err, fs.ErrPermission) {
		return fail(msg.New("app.trashNeedsAccess", nil))
	}
	return fail(msg.New("app.trashUnreadableLogged", nil))
}
