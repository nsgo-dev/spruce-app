package maintenance

import (
	"context"
	"time"

	"spruce/apps/spruce/internal/engine/execx"
	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/engine/taskresult"
)

const quickLookTimeout = 30 * time.Second

// quickLookTask resets the Quick Look server and its generators (qlmanage -r) and the thumbnail disk cache (qlmanage -r cache). Both act on the current user's Quick Look only and need no administrator rights; previews are regenerated on demand.
func quickLookTask() TaskImpl {
	return TaskImpl{
		Task: Task{
			ID:               "quicklook",
			Title:            msg.New("maintenance.quickLookTitle", nil),
			Description:      msg.New("maintenance.quickLookDescription", nil),
			Icon:             IconPreview,
			DefaultOn:        true,
			NeedsAdmin:       false,
			EstimatedSeconds: 2,
		},
		Run: runQuickLook,
	}
}

func runQuickLook(ctx context.Context, env Env) taskresult.Result {
	for _, args := range [][]string{{"-r"}, {"-r", "cache"}} {
		cmd := execx.Command{Name: pathQlmanage, Args: args, Timeout: quickLookTimeout}
		if _, err := env.Runner.Run(ctx, cmd); err != nil {
			return commandFailure(msg.New("maintenance.quickLookFailed", nil), cmd, err)
		}
	}
	return taskresult.Result{Outcome: taskresult.Applied, Msg: msg.New("maintenance.quickLookDone", nil)}
}
