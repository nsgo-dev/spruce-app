// Package cli is Spruce's command line: subcommands of the same executable that main detects (IsCommand) before the app starts, the way it detects the elevated child. It runs on the app's engine (the same merged scan, cards, clean controller, history and undo ledger), never takes the app's single-instance lock and shares only the clean lock with it, so the two never delete at the same time.
//
// Every command is read-only by default. clean deletes only with --yes, through app.Cleanup like a card of 概览, so every check of the engine applies: the scanned roots, the exclusions, the check of each item right before it is moved, Item.Hold and the second git check of build output. restore (macOS) puts back only with --yes, through app.Restore.
//
// Output is aligned text on stdout, or with --json one JSON object ({"version":1,"command":…}; an error is {"version":1,"error":…}). Progress and notes go to stderr. Exit codes are the Exit constants. Text is in Deps.Language, which main chooses with Language, from the catalog in locales; --json is in Simplified Chinese whatever the language.
//
// The package needs no running app: of NSGo it uses only i18n, through the catalogs and internal/ui/format.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/cli/locales"
	"spruce/apps/spruce/internal/engine/cleanup"
	"spruce/apps/spruce/internal/engine/history"
	"spruce/apps/spruce/internal/engine/schedule"
	"spruce/apps/spruce/internal/engine/settings"
	"spruce/apps/spruce/internal/engine/undo"
)

// Exit codes of Main.
const (
	// ExitOK is success, including nothing to do and a dry run.
	ExitOK = 0
	// ExitFailed is a failure.
	ExitFailed = 1
	// ExitUsage is a usage error: an unknown command, flag or ID, or flags that do not go together.
	ExitUsage = 2
	// ExitPartial is a command that did part of its work: an item failed or was held, or a source of the check failed.
	ExitPartial = 3
	// ExitBusy is another clean running, in another Spruce process or this one.
	ExitBusy = 4
	// ExitInterrupted is a command stopped by Ctrl+C or SIGTERM.
	ExitInterrupted = 130
)

// Engine is what the commands run on: main implements it over the app's engine, tests over fakes.
type Engine interface {
	// Scan runs the merged foreground scan (app.CleanerSmartScan) and remembers it for Clean.
	Scan(ctx context.Context, progress func(cleanup.Progress)) (cleanup.ScanResult, error)
	// InstalledApps names the installed apps, for the installers card's reason.
	InstalledApps(ctx context.Context) ([]string, error)
	// Settings are the user's current settings.
	Settings() settings.AppSettings
	// SettingsProblem says why the stored settings, and with them the exclusions, do not apply.
	SettingsProblem() settings.LoadProblem
	// Clean cleans req from the last Scan through app.Cleanup.CleanWith, recorded as opts says.
	Clean(ctx context.Context, req cleanup.CleanRequest, opts app.CleanOptions, progress func(cleanup.Progress)) (app.CleanRun, error)
	// History lists up to limit recorded runs, newest first.
	History(limit int) ([]history.Run, error)
	// Restorable is app.History.Restorable: the runs 放回原处 can still put back.
	Restorable(runs []history.Run, now time.Time) map[string]bool
	// Entry is the undo ledger's entry of a run.
	Entry(runID string) (undo.Entry, error)
	// Restore is app.Restore.Run.
	Restore(ctx context.Context, runID string) (app.RestoreOutcome, error)
	// RecoverInterrupted is app.RecoverInterrupted: it records the cleans a Spruce process ended in the middle of, so history and restore see them without the app being opened first.
	RecoverInterrupted(ctx context.Context)
}

// Deps is what Main needs besides the arguments.
type Deps struct {
	// Engine builds the engine over the given scan sources (nil: all three), once per command; help and version never call it.
	Engine func(sources []string) (Engine, error)
	// Version is the app's version, "" for a development build.
	Version string
	// Home is the user's home folder: paths under it print as "~/…".
	Home string
	// Language is the language of the text on the terminal (Language).
	Language string
	// GOOS is runtime.GOOS (tests pass the other platform).
	GOOS string
	// CanRestore is trash.CanRestore(): whether restore works on this platform.
	CanRestore bool
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// commands are the first arguments IsCommand recognises, with the command each runs.
var commands = map[string]string{
	"scan":            "scan",
	"recommendations": "recommendations",
	"list":            "recommendations",
	"clean":           "clean",
	"projects":        "projects",
	"history":         "history",
	"restore":         "restore",
	"help":            "help",
	"--help":          "help",
	"-h":              "help",
	"version":         "version",
}

// IsCommand reports whether args (os.Args[1:]) start a known command of the command line rather than the app. Finder, Explorer, the login item and the single-instance hand-off never pass these words, and none of them is the elevated child's flag.
func IsCommand(args []string) bool {
	if len(args) == 0 {
		return false
	}
	_, ok := commands[args[0]]
	return ok
}

// Main runs the command args names (os.Args[1:]; an args[0] IsCommand does not accept is an unknown command, a usage error), writing its output to stdout and progress and notes to stderr, and returns the exit code. Cancelling ctx (Ctrl+C) stops a scan, or a clean after its current item, and returns ExitInterrupted.
func Main(ctx context.Context, args []string, d Deps, stdout, stderr io.Writer) int {
	if d.Now == nil {
		d.Now = time.Now
	}
	r := &run{ctx: ctx, d: d, stdout: stdout, stderr: stderr, json: wantsJSON(args)}
	if len(args) == 0 {
		return r.usage(failure(locales.Messages.MissingCommand), "")
	}
	name, ok := commands[args[0]]
	if !ok {
		return r.unknown(args[0])
	}
	r.command = name
	rest := args[1:]
	switch name {
	case "scan":
		return r.scan(rest)
	case "recommendations":
		return r.recommendations(rest)
	case "clean":
		return r.clean(rest)
	case "projects":
		return r.projects(rest)
	case "history":
		return r.history(rest)
	case "restore":
		return r.restore(rest)
	case "version":
		return r.version(rest)
	}
	return r.help(rest)
}

// run is one command's state: where it writes and how.
type run struct {
	ctx            context.Context
	d              Deps
	stdout, stderr io.Writer
	command        string
	// json is --json: one JSON object on stdout.
	json bool
}

// usage reports a usage error and returns ExitUsage; command names the help to point at ("" for the general one).
func (r *run) usage(err error, command string) int {
	if r.json {
		r.writeError(errorText(jsonLang, err))
		return ExitUsage
	}
	hint := "spruce help"
	if command != "" {
		hint += " " + command
	}
	fmt.Fprintf(r.stderr, "%s\n%s\n", r.say().ErrorLine(errorText(r.d.Language, err)), r.say().UsageHint(hint))
	return ExitUsage
}

// unknown reports a command that does not exist, with the general help, and returns ExitUsage.
func (r *run) unknown(name string) int {
	name = strconv.Quote(name)
	if r.json {
		r.writeError(locales.In(jsonLang).UnknownCommand(name))
		return ExitUsage
	}
	fmt.Fprintf(r.stderr, "%s\n\n%s", r.say().ErrorLine(r.say().UnknownCommand(name)), r.generalHelp())
	return ExitUsage
}

// RefuseRoot is what the command line does when it runs as root (sudo): it reports, as JSON when args ask for it, that it only cleans the current user's files, and returns ExitUsage without opening the data folder. Root's files there would lock the user's own Spruce out of its lock, history and ledger, and its moves would miss the user's Trash. lang is Deps.Language.
func RefuseRoot(lang string, args []string, stdout, stderr io.Writer) int {
	r := &run{d: Deps{Language: lang}, stdout: stdout, stderr: stderr, json: wantsJSON(args)}
	r.report(failure(locales.Messages.NoRoot))
	return ExitUsage
}

// fail reports err and returns the exit code it stands for: ExitInterrupted once ctx ended, ExitBusy for another clean, ExitFailed otherwise.
func (r *run) fail(err error) int {
	code := ExitFailed
	switch {
	case r.ctx.Err() != nil:
		code, err = ExitInterrupted, failure(locales.Messages.Interrupted)
	case errors.Is(err, schedule.ErrBusyElsewhere), errors.Is(err, schedule.ErrBusy), errors.Is(err, cleanup.ErrBusy):
		code, err = ExitBusy, failure(locales.Messages.Busy)
	}
	r.report(err)
	return code
}

// report writes err: to stderr, or as the JSON output.
func (r *run) report(err error) {
	if r.json {
		r.writeError(errorText(jsonLang, err))
	} else {
		fmt.Fprintln(r.stderr, r.say().ErrorLine(errorText(r.d.Language, err)))
	}
}

// engine builds the engine over sources.
func (r *run) engine(sources []string) (Engine, error) {
	if r.d.Engine == nil {
		return nil, failure(locales.Messages.NoEngine)
	}
	eng, err := r.d.Engine(sources)
	if err != nil {
		return nil, err
	}
	switch p := eng.SettingsProblem(); p.Kind {
	case settings.LoadCorrupt:
		r.note(r.say().SettingsCorrupt(p.Copy))
	case settings.LoadUnreadable:
		r.note(r.say().SettingsUnreadable())
	}
	return eng, nil
}

// note writes a line for the user to stderr, in text and JSON mode alike.
func (r *run) note(line string) { fmt.Fprintln(r.stderr, line) }
