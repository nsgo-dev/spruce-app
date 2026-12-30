package shared

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/ui/format"
	"spruce/apps/spruce/internal/ui/shared/locales"
	"spruce/apps/spruce/internal/ui/store"
)

// lastCleanLookback is how many recent runs are searched for a page's last clean.
const lastCleanLookback = 100

// LastCleanText describes a recorded clean in one line in lang, a BCP 47 tag, e.g. "Last cleanup: 3 days ago, 1.2 GB freed".
func LastCleanText(lang string, run history.Run, now time.Time) string {
	f, msgs := format.In(lang), locales.In(lang)
	when := f.Relative(run.EndedAt, now)
	if when == "" {
		when = f.Relative(run.StartedAt, now)
	}
	var freed, trashed int64
	if s := run.Summary; s != nil {
		freed, trashed = s.Freed, s.Trashed
	}
	switch {
	case freed > 0 && trashed > 0:
		return msgs.LastCleanBoth(when, format.Bytes(freed), format.Bytes(trashed), f.Trash())
	case freed > 0:
		return msgs.LastCleanFreed(when, format.Bytes(freed))
	case trashed > 0:
		return msgs.LastCleanTrashed(when, format.Bytes(trashed), f.Trash())
	}
	return msgs.LastClean(when)
}

// LastClean returns a function reporting the newest recorded run of kind among the recent history, nil when there is none, read again whenever the history changes. Call it in a page's component; the reads stop when the page goes.
func LastClean(cx *core.Scope, kind history.Kind) func() *history.Run {
	h := store.Use(cx).History
	ctx := cx.Context()
	last := core.NewSignalFunc[*history.Run](cx, nil, nil)
	seq := 0
	cx.Effect(func() {
		h.Generation()
		seq++
		mine := seq
		h.Load(cx, ctx, lastCleanLookback, func(runs []history.Run, err error) {
			if mine != seq || err != nil {
				return
			}
			for _, r := range runs {
				if r.Kind == kind {
					last.Set(&r)
					return
				}
			}
			last.Set(nil)
		})
	})
	return last.Get
}
