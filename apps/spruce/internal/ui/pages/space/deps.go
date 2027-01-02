package space

import (
	"context"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/askai"
)

// Service is the 空间透视 flow: *app.Space. The start screen's disks and folders come from store.Locations.
type Service interface {
	Scan(ctx context.Context, path string, progress func(app.SpaceProgress)) (app.SpaceSummary, error)
	Current() *app.SpaceSummary
	Children(scanID string, id int) (app.SpaceListing, error)
	Folder(scanID, path string) (app.SpaceListing, error)
	LargeFiles(scanID string) ([]app.SpaceEntry, error)
	Trash(ctx context.Context, scanID string, paths []string) (app.SpaceTrashResult, error)
}

// Files shows items in Finder or Explorer: *app.Files.
type Files interface {
	Reveal(ctx context.Context, path string) error
}

// Asker asks an AI tool what an entry is: *askai.Service. Hide is a path as it is sent.
type Asker interface {
	Tools() []askai.Tool
	Hide(path string) string
	Ask(ctx context.Context, tool string, q askai.Question) (askai.Answer, error)
}

// Deps are what the page reads, provided by the shell with DepsKey.
type Deps struct {
	Space Service
	Files Files
	// Ask is nil where nothing can be asked.
	Ask Asker
}

// DepsKey provides the page's Deps.
var DepsKey = core.NewKey[Deps]("spruce.space", Deps{})
