package health

import (
	"context"

	"github.com/shirou/gopsutil/v4/process"
)

func displayName(ctx context.Context, p *process.Process) string {
	name, _ := p.NameWithContext(ctx)
	return name
}
