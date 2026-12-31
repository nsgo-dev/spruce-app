package store

import (
	"context"
	"testing"
	"time"

	"spruce/apps/spruce/internal/app"
)

// slowUndo is a fakeOverview whose Undo waits for release and counts.
type slowUndo struct {
	*fakeOverview
	release chan struct{}
	runs    chan string
}

func (s slowUndo) Undo(_ context.Context, runID string, _ ...string) (app.RestoreOutcome, error) {
	s.runs <- runID
	<-s.release
	return app.RestoreOutcome{RunID: "restore", Restored: 2}, nil
}

// TestUndoRunsOnceForTheToast: 撤销 is there with a toast that offers it, runs once however often it is started, and then says how it went.
func TestUndoRunsOnceForTheToast(t *testing.T) {
	h := newHost(t)
	open := make(chan struct{})
	close(open)
	svc := slowUndo{fakeOverview: &fakeOverview{ch: make(chan app.OverviewState), block: open}, release: make(chan struct{}), runs: make(chan string, 4)}
	st := storesWith(t, h, svc)
	st.Undo.Start()
	if st.Undo.Offered() || st.Undo.Running() {
		t.Fatal("an undo without a toast")
	}
	st.Toasts.Show(Toast{Text: "没有撤销", Duration: time.Second})
	if st.Undo.Offered() {
		t.Error("offered by a toast without 撤销")
	}
	st.Toasts.Show(Toast{Text: "已移到废纸篓 1 GB", UndoRun: "run-1", Duration: time.Second})
	if !st.Undo.Offered() {
		t.Fatal("not offered")
	}
	trash := st.Trash.Generation()
	st.Undo.Start()
	st.Undo.Start()
	if st.Undo.Offered() || !st.Undo.Running() {
		t.Error("still offered while it runs")
	}
	close(svc.release)
	h.until(t, func() bool { return !st.Undo.Running() })
	if got := st.Toasts.Current(); got == nil || got.In("zh-Hans") != "已放回原处 2 项" || st.Undo.Offered() {
		t.Errorf("toast %+v", got)
	}
	if st.Trash.Generation() == trash {
		t.Error("the Trash is not read again")
	}
	if len(svc.runs) != 1 || <-svc.runs != "run-1" {
		t.Errorf("%d more runs", len(svc.runs))
	}
}
