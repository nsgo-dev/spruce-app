package trash

import "context"

// canRestore is false: the shell says where an item went in the Recycle Bin, but the $Recycle.Bin layout is not documented and Spruce does not move items out of it, so moves to the Recycle Bin keep their confirmation and are not put back by Spruce.
const canRestore = false

type windowsRestorer struct{}

func systemRestorer() Restorer { return windowsRestorer{} }

func inTrash(string) bool { return false }

func inTrashNow() func(string) bool { return inTrash }

func (windowsRestorer) Restore(context.Context, RestoreRequest) (string, error) {
	return "", ErrRestoreUnsupported
}
