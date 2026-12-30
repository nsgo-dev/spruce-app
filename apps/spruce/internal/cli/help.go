package cli

import (
	"fmt"
	"strconv"
	"strings"

	"spruce/apps/spruce/internal/cli/locales"
	"spruce/apps/spruce/internal/ui/format"
)

// commandHelp is spruce help <command>, by command, with what the system calls its Trash and whether restore works on this platform.
var commandHelp = map[string]func(m locales.Messages, trash string, restore bool) string{
	"scan":            func(m locales.Messages, _ string, _ bool) string { return m.HelpScan() },
	"recommendations": func(m locales.Messages, _ string, _ bool) string { return m.HelpRecommendations() },
	"clean": func(m locales.Messages, trash string, restore bool) string {
		// The sentence about putting moves back is left out where restore is not available (Windows).
		if restore {
			return m.HelpClean("yes", trash)
		}
		return m.HelpClean("no", trash)
	},
	"projects": func(m locales.Messages, _ string, _ bool) string { return m.HelpProjects() },
	"history":  func(m locales.Messages, _ string, _ bool) string { return m.HelpHistory() },
	"restore":  func(m locales.Messages, trash string, _ bool) string { return m.HelpRestore(trash) },
	"version":  func(m locales.Messages, _ string, _ bool) string { return m.HelpVersion() },
	"help":     func(m locales.Messages, _ string, _ bool) string { return m.HelpHelp() },
}

func (r *run) help(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(r.stdout, r.generalHelp())
		return ExitOK
	}
	if write, ok := commandHelp[commands[args[0]]]; ok && len(args) == 1 {
		fmt.Fprint(r.stdout, write(r.say(), r.trash(), r.d.CanRestore))
		return ExitOK
	}
	if len(args) > 1 {
		return r.usage(extraArgument(args[1]), "")
	}
	return r.usage(failure(func(m locales.Messages) string {
		return m.NoSuchCommand(strconv.Quote(strings.TrimSpace(args[0])))
	}), "")
}

// generalHelp is spruce help.
func (r *run) generalHelp() string { return r.say().Help(r.trash()) }

// trash is what the system calls the Trash, in the user's language.
func (r *run) trash() string { return format.In(r.d.Language).Trash() }
