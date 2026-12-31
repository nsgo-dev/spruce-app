package trash

import (
	"context"
	"errors"
)

// Open is only on Windows: on macOS Spruce puts items back itself.
func Open(context.Context) error { return errors.ErrUnsupported }
