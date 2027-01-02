package spacefake

import (
	"context"
	"strings"
	"sync"

	"spruce/apps/spruce/internal/engine/askai"
)

// Asker is a fake *askai.Service with two tools, or those of Installed.
type Asker struct {
	Installed []askai.Tool
	// OnAsk answers a question; without it a question waits until its ctx ends.
	OnAsk func(tool string, q askai.Question) (askai.Answer, error)

	mu      sync.Mutex
	asked   []string
	stopped int
}

// Tools implements the page's Asker.
func (a *Asker) Tools() []askai.Tool {
	if a.Installed != nil {
		return a.Installed
	}
	return []askai.Tool{{ID: "claude", Name: "Claude"}, {ID: "codex", Name: "Codex"}}
}

// Hide implements the page's Asker.
func (a *Asker) Hide(path string) string {
	if rest, ok := strings.CutPrefix(path, Home); ok {
		return "~" + rest
	}
	return path
}

// Ask implements the page's Asker.
func (a *Asker) Ask(ctx context.Context, tool string, q askai.Question) (askai.Answer, error) {
	a.mu.Lock()
	a.asked = append(a.asked, tool+" "+q.Path+" "+q.Language)
	a.mu.Unlock()
	if a.OnAsk == nil {
		<-ctx.Done()
		a.mu.Lock()
		defer a.mu.Unlock()
		a.stopped++
		return askai.Answer{}, ctx.Err()
	}
	return a.OnAsk(tool, q)
}

// Asked are the questions so far, each as its tool, path and language, and how many of them were stopped.
func (a *Asker) Asked() (questions []string, stopped int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.asked...), a.stopped
}
