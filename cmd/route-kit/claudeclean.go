package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/humaux/route-kit/data"
	cladapter "github.com/humaux/route-kit/internal/adapter/claudeclean"
	"github.com/humaux/route-kit/internal/adapter/system"
	"github.com/humaux/route-kit/internal/app"
	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

var errFlagConflict = errors.New("claudeclean: conflicting flags")

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

type claudeFlags struct {
	level      *string
	dataSource fs.FS
	configDir  *string
	json       *bool
	apply      *bool
	yes        *bool
	oldBackup  *stringList
	skipCheck  *bool
	verbose    *bool
}

func newClaudeFlags(subcommand string, args []string) claudeFlags {
	fs2 := flag.NewFlagSet("claude-clean "+subcommand, flag.ExitOnError)
	oldBackup := &stringList{}
	f := claudeFlags{
		level:      fs2.String("level", "all", "cleanup layer: low, medium, high or all"),
		dataSource: data.ClaudeClean,
		configDir:  fs2.String("config-dir", "", "Claude config directory (default: $CLAUDE_CONFIG_DIR, then ~/.claude)"),
		json:       fs2.Bool("json", false, "print the result as JSON"),
		oldBackup:  oldBackup,
		verbose:    fs2.Bool("verbose", false, "print every step instead of the summary"),
	}
	if subcommand == "apply" {
		f.apply = fs2.Bool("apply", false, "execute the plan")
		f.yes = fs2.Bool("yes", false, "skip the CONFIRM prompt (non-interactive runs only)")
		f.skipCheck = fs2.Bool("skip-process-check", false, "skip the process check when neither ps nor lsof can list processes (requires CONFIRM, cannot be combined with --yes)")
	}
	fs2.Var(oldBackup, "old-backups", "extra directory that may hold route-kit backup batches from older versions (repeatable)")
	fs2.Func("data", "override the bundled cleanup manifests with files from this directory", func(dir string) error {
		if dir == "" {
			return errors.New("directory must not be empty")
		}
		f.dataSource = os.DirFS(dir)
		return nil
	})
	mustParse(fs2, args)
	if fs2.NArg() != 0 {
		fmt.Fprintln(os.Stderr, fs2.Name()+": unexpected positional argument")
		os.Exit(2)
	}
	return f
}

func runClaudeClean(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: route-kit claude-clean <plan|apply> [flags]")
		os.Exit(2)
	}
	switch args[0] {
	case "plan":
		runClaudePlan(args[1:])
	case "apply":
		runClaudeApply(args[1:])
	case "restore", "purge-backup":
		fmt.Fprintf(os.Stderr, "claude-clean: %s was removed. Cleanup now deletes directly without a backup. Review historical backup batches with claude-clean plan --level high. Add --old-backups <dir> for each custom backup directory.\n", args[0])
		os.Exit(2)
	default:
		fmt.Fprintf(os.Stderr, "claude-clean: unknown subcommand %q\n", args[0])
		os.Exit(2)
	}
}

func runClaudePlan(args []string) {
	f := newClaudeFlags("plan", args)
	level, err := claudeclean.ParseLevel(*f.level)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean plan:", err)
		os.Exit(2)
	}
	root, err := claudeRoot(*f.configDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean plan:", err)
		os.Exit(2)
	}
	ports, err := claudePorts(f.dataSource, root, oldBackupRoots(*f.oldBackup))
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean plan:", err)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	result, err := app.ClaudePlan(ctx, ports, claudeOptions(level, root))
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean plan:", err)
		os.Exit(1)
	}
	if *f.json {
		writeJSON(os.Stdout, result)
		return
	}
	printClaudePlan(result, *f.verbose)
}

func runClaudeApply(args []string) {
	f := newClaudeFlags("apply", args)
	if err := validateClaudeFlags(f); err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean apply:", err)
		os.Exit(2)
	}
	level, err := claudeclean.ParseLevel(*f.level)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean apply:", err)
		os.Exit(2)
	}
	root, err := claudeRoot(*f.configDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean apply:", err)
		os.Exit(2)
	}
	ports, err := claudePorts(f.dataSource, root, oldBackupRoots(*f.oldBackup))
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean apply:", err)
		os.Exit(2)
	}
	opts := claudeOptions(level, root)
	if *f.apply {
		opts.SkipProcessCheck = *f.skipCheck
		opts.Confirm = claudeConfirm(*f.yes, *f.skipCheck)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()

	if !*f.apply {
		result, err := app.ClaudePlan(ctx, ports, opts)
		if err != nil {
			fmt.Fprintln(os.Stderr, "claude-clean apply:", err)
			os.Exit(1)
		}
		if *f.json {
			writeJSON(os.Stdout, result)
			return
		}
		printClaudePlan(result, *f.verbose)
		if *f.skipCheck {
			fmt.Println("dry run: --skip-process-check only takes effect with --apply")
		}
		if !result.Plan.Empty() {
			fmt.Println()
			fmt.Println("dry run: nothing was deleted (pass --apply to execute)")
		}
		return
	}

	result, err := app.ClaudeApply(ctx, ports, opts)
	if status := reportClaudeApply(os.Stdout, os.Stderr, *f.json, result, err); status != 0 {
		os.Exit(status)
	}
}

func reportClaudeApply(stdout, stderr io.Writer, jsonOutput bool, result app.ClaudeApplyResult, err error) int {
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "claude-clean apply:", err)
		if errors.Is(err, port.ErrProcessCheckUnavailable) {
			_, _ = fmt.Fprintln(stderr, "quit Claude Code and Claude Desktop first, then rerun with --skip-process-check from a terminal")
		}
		if failure := result.Failure; failure != nil {
			if jsonOutput {
				writeJSON(stdout, result)
			} else {
				printClaudeApplyFailure(stderr, result, failure)
			}
		}
		return 1
	}
	if jsonOutput {
		writeJSON(stdout, result)
	} else {
		if result.Plan.Empty() {
			_ = printClaudeWarnings(stderr, result.Plan.Warnings)
		}
		printClaudeApply(stdout, result)
	}
	return 0
}

func validateClaudeFlags(f claudeFlags) error {
	if *f.skipCheck && *f.yes {
		return fmt.Errorf("%w: --skip-process-check cannot be combined with --yes", errFlagConflict)
	}
	return nil
}

func claudePorts(source fs.FS, root claudeclean.ConfigRoot, oldBackups []string) (app.ClaudePorts, error) {
	data, err := cladapter.LoadData(source)
	if err != nil {
		return app.ClaudePorts{}, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return app.ClaudePorts{}, err
	}
	credentials := system.NewClaudeCredentialStore()
	processes := system.NewClaudeProcessChecker()
	if filepath.Clean(root.Path) != filepath.Join(home, ".claude") {
		if setter, ok := processes.(port.ClaudeConfigDirSetter); ok {
			setter.SetClaudeConfigDir(root.Path)
		}
	}
	return app.ClaudePorts{
		Inventory: &cladapter.Scanner{
			Home:              home,
			ConfigDir:         root.Path,
			RootSource:        root.Source,
			GOOS:              runtime.GOOS,
			Data:              data,
			Credentials:       credentials,
			LegacyBackupRoots: oldBackups,
		},
		Remover:         cladapter.Remover{},
		JSON:            cladapter.JSONEditor{},
		Credentials:     credentials,
		CredentialFiles: cladapter.CredentialFileStore{},
		Processes:       processes,
	}, nil
}

func claudeRoot(flagValue string) (claudeclean.ConfigRoot, error) {
	if flagValue != "" {
		dir, err := absoluteDir(flagValue)
		if err != nil {
			return claudeclean.ConfigRoot{}, err
		}
		return claudeclean.ConfigRoot{Path: dir, Source: claudeclean.RootFlag}, nil
	}
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		resolved, err := absoluteDir(dir)
		if err != nil {
			return claudeclean.ConfigRoot{}, err
		}
		return claudeclean.ConfigRoot{Path: resolved, Source: claudeclean.RootEnvironment}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return claudeclean.ConfigRoot{}, err
	}
	return claudeclean.ConfigRoot{Path: filepath.Join(home, ".claude"), Source: claudeclean.RootDefault}, nil
}

func absoluteDir(path string) (string, error) {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, path[2:])
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("claudeclean: resolve config dir %q: %w", path, err)
	}
	return abs, nil
}

func claudeOptions(level claudeclean.Level, root claudeclean.ConfigRoot) app.ClaudeOptions {
	return app.ClaudeOptions{
		Level:     level,
		ConfigDir: root.Path,
	}
}

func oldBackupRoots(extra []string) []string {
	var roots []string
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots, filepath.Join(home, "route-kit-backups"))
	}
	if dir, err := os.UserConfigDir(); err == nil {
		roots = append(roots, filepath.Join(dir, "route-kit", "claude-clean"))
	}
	return append(roots, extra...)
}

func claudeConfirm(yes, skip bool) func(claudeclean.Plan) error {
	return func(plan claudeclean.Plan) error {
		return confirmClaude(plan, os.Stdin, os.Stderr, isClaudeTerminal(os.Stdin), yes, skip)
	}
}

func confirmClaude(plan claudeclean.Plan, stdin io.Reader, stderr io.Writer, terminal, yes, skip bool) error {
	if err := printClaudeWarnings(stderr, plan.Warnings); err != nil {
		return fmt.Errorf("%w: could not display scan warnings", app.ErrConfirmRequired)
	}
	if !terminal {
		if yes && !skip {
			return nil
		}
		if skip {
			return fmt.Errorf("%w: stdin is not a terminal, but --skip-process-check always needs CONFIRM typed in a terminal", app.ErrConfirmRequired)
		}
		return fmt.Errorf("%w: stdin is not a terminal, pass --yes to run non-interactively", app.ErrConfirmRequired)
	}
	var preview strings.Builder
	if len(plan.Steps) > 0 {
		printClaudeSummary(&preview, plan)
		fmt.Fprintln(&preview, "steps:")
		for _, step := range plan.Steps {
			fmt.Fprintf(&preview, "  %s (%s)\n", claudeStepLine(step), stepNote(step))
		}
	}
	printPendingBrowsers(&preview, plan.Guided)
	if skip {
		fmt.Fprintln(&preview, "process check: skipped. Claude Code or Claude Desktop may still be running; quit both before continuing.")
	}
	fmt.Fprint(&preview, "type CONFIRM to continue: ")
	if _, err := io.WriteString(stderr, preview.String()); err != nil {
		return fmt.Errorf("%w: could not display the confirmation prompt", app.ErrConfirmRequired)
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil {
		return fmt.Errorf("%w: could not read a complete confirmation line", app.ErrConfirmRequired)
	}
	if strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r") != "CONFIRM" {
		return fmt.Errorf("%w: input did not match CONFIRM", app.ErrConfirmRequired)
	}
	return nil
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func printClaudeWarnings(w io.Writer, warnings []string) error {
	for _, warning := range warnings {
		if _, err := fmt.Fprintf(w, "warning: %s\n", printableClaudeText(warning)); err != nil {
			return err
		}
	}
	return nil
}

func printClaudePlan(result app.ClaudePlanResult, verbose bool) {
	plan := result.Plan
	fmt.Printf("claude-clean plan (level: %s)\n", plan.Level)
	fmt.Printf("config dir: %s (%s)\n", plan.Root.Path, rootSourceLabel(plan.Root.Source))
	if plan.Empty() {
		fmt.Println("nothing to clean in this layer")
	} else if len(plan.Steps) > 0 {
		printClaudeSummary(os.Stdout, plan)
	}
	if n := countLegacyBackups(plan); n > 0 {
		fmt.Printf("old route-kit backup batches selected for deletion: %d, %s\n", n, humanBytes(plan.LegacyBytes))
		if verbose {
			for _, step := range plan.Steps {
				if step.LegacyBackup {
					fmt.Printf("  %s\n", stepTarget(step))
				}
			}
		}
	}
	for _, report := range plan.JSONReports {
		if report.Field != "" {
			fmt.Printf("%s: %s keeps %d entry/entries with its MCP subkeys, deletes %d entirely\n",
				report.Path, report.Field, report.Kept, report.Removed)
		}
		if len(report.NewKeys) > 0 {
			fmt.Printf("%s: %d key(s) not in the known list, removed by default: %s\n",
				report.Path, len(report.NewKeys), strings.Join(report.NewKeys, ", "))
		}
	}
	for _, note := range plan.Notes {
		fmt.Println(note)
	}
	if len(plan.Browsers) > 0 && (plan.Level == claudeclean.LevelAll || plan.Level == claudeclean.LevelHigh) {
		fmt.Println("browsers (manual, the program never touches browser files):")
		for _, b := range plan.Browsers {
			fmt.Printf("  %s: %d profile(s) under %s\n", b.Browser, len(b.Profiles), b.DataPath)
		}
		for _, g := range plan.Guided {
			printGuided(os.Stdout, g)
		}
		if len(plan.Guided) == 0 {
			fmt.Println("  no profile found, so there is nothing to clear by hand")
		} else {
			fmt.Println("  remove the Claude in Chrome extension if it is installed")
		}
		fmt.Println("  do not clear google.com or apple.com: that would sign you out of every Google or Apple service")
	}
	_ = printClaudeWarnings(os.Stdout, plan.Warnings)
	if n := len(plan.Unrecognized); n > 0 {
		fmt.Printf("not in the data file, so not processed: %d item(s)\n", n)
		if verbose {
			for _, path := range plan.Unrecognized {
				fmt.Printf("  %s\n", path)
			}
		}
	}
	if verbose && len(plan.Steps) > 0 {
		fmt.Println("steps:")
		for _, step := range plan.Steps {
			fmt.Printf("  %s (%s)\n", claudeStepLine(step), stepNote(step))
		}
	} else if len(plan.Steps) > 0 {
		fmt.Println("run with --verbose to list every step")
	}
	var set, unset []string
	for name, on := range result.Telemetry {
		if on {
			set = append(set, name)
		} else {
			unset = append(unset, name)
		}
	}
	sort.Strings(set)
	sort.Strings(unset)
	fmt.Printf("telemetry variables set: %s\n", strings.Join(set, ", "))
	fmt.Printf("telemetry variables unset: %s (claude-clean does not change them, use posture for the network side)\n", strings.Join(unset, ", "))
	printPromptHistoryHint(result)
}

func countLegacyBackups(plan claudeclean.Plan) int {
	n := 0
	for _, step := range plan.Steps {
		if step.LegacyBackup {
			n++
		}
	}
	return n
}

func rootSourceLabel(source claudeclean.RootSource) string {
	switch source {
	case claudeclean.RootEnvironment:
		return "from CLAUDE_CONFIG_DIR"
	case claudeclean.RootFlag:
		return "from --config-dir"
	case claudeclean.RootDefault:
		return "default"
	}
	return "unknown"
}

func printPromptHistoryHint(result app.ClaudePlanResult) {
	if result.SkipPromptHistory {
		fmt.Println("CLAUDE_CODE_SKIP_PROMPT_HISTORY is set: new sessions are not written to disk, and --resume and --continue will not work")
	} else {
		fmt.Println("CLAUDE_CODE_SKIP_PROMPT_HISTORY is not set: sessions are written to disk")
	}
	if result.CleanupPeriodDays != nil {
		fmt.Printf("cleanupPeriodDays: %d (the client deletes transcripts older than this)\n", *result.CleanupPeriodDays)
	} else if !result.SettingsUnavailable {
		fmt.Println("cleanupPeriodDays: not set in settings.json, so the client default applies")
	}
	if result.DesktopSessionCleanupPeriodDays != nil {
		fmt.Printf("desktopSessionCleanupPeriodDays: %d (Claude Desktop and Cowork delete session records older than this)\n", *result.DesktopSessionCleanupPeriodDays)
	} else if !result.SettingsUnavailable {
		fmt.Println("desktopSessionCleanupPeriodDays: not set in settings.json, so Desktop and Cowork keep their session records until you delete them")
	}
}

func printClaudeSummary(w io.Writer, plan claudeclean.Plan) {
	if plan.Irreversible {
		_, _ = fmt.Fprintln(w, "this deletion cannot be undone")
	}
	_, _ = fmt.Fprintf(w, "summary: %d item(s), %s\n", len(plan.Steps), humanBytes(plan.TotalBytes))
	counts := make(map[claudeclean.Level]int, 3)
	sizes := make(map[claudeclean.Level]int64, 3)
	for _, step := range plan.Steps {
		counts[step.Level]++
		sizes[step.Level] += step.Bytes
	}
	for _, level := range []claudeclean.Level{claudeclean.LevelLow, claudeclean.LevelMedium, claudeclean.LevelHigh} {
		n := counts[level]
		if n == 0 {
			continue
		}
		_, _ = fmt.Fprintf(w, "  %-6s %3d item(s)  %10s\n", level, n, humanBytes(sizes[level]))
	}
	_, _ = fmt.Fprintf(w, "  cowork sessions and VM images: %s\n", humanBytes(plan.CoworkBytes))
}

func printPendingBrowsers(w io.Writer, guided []claudeclean.GuidedStep) {
	if len(guided) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "still to do by hand (the program did not touch any browser):")
	for _, g := range guided {
		printGuided(w, g)
	}
	_, _ = fmt.Fprintln(w, "  remove the Claude in Chrome extension if it is installed")
}

func printGuided(w io.Writer, g claudeclean.GuidedStep) {
	_, _ = fmt.Fprintf(w, "  - %s %s: sign out at claude.ai, then clear %s\n", g.Browser, g.Profile, strings.Join(g.Domains, ", "))
	if g.SettingsURL != "" {
		_, _ = fmt.Fprintf(w, "    address: %s\n", g.SettingsURL)
	}
	if g.MenuPath != "" {
		_, _ = fmt.Fprintf(w, "    menu: %s\n", g.MenuPath)
	}
}

func claudeStepLine(step claudeclean.Step) string {
	target := stepTarget(step)
	if len(step.Subfields) > 0 {
		target += " (keep subkeys: " + strings.Join(step.Subfields, ", ") + ")"
	}
	return fmt.Sprintf("%-6s %-18s %10s  %s", step.Level, step.Action, humanBytes(step.Bytes), printableClaudeText(target))
}

func printableClaudeText(text string) string {
	if strings.IndexFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return fmt.Sprintf("%q", text)
	}
	return text
}

func stepTarget(step claudeclean.Step) string {
	if step.Field != "" {
		return step.Path + " → " + step.Field
	}
	return step.Path
}

func stepNote(step claudeclean.Step) string {
	switch step.Kind {
	case claudeclean.KindCredential, claudeclean.KindCredentialFile:
		return "cannot be restored, sign in again after deletion"
	case claudeclean.KindJSONKeep, claudeclean.KindBrowserProfile:
		return "not removable"
	case claudeclean.KindDir, claudeclean.KindFile, claudeclean.KindFileGlob, claudeclean.KindJSONField, claudeclean.KindJSONSubfield:
		return "cannot be restored"
	}
	return "cannot be restored"
}

func printClaudeApply(w io.Writer, result app.ClaudeApplyResult) {
	if result.ProcessCheck != "" {
		_, _ = fmt.Fprintf(w, "process check: %s\n", result.ProcessCheck)
	}
	if len(result.Deleted) > 0 {
		_, _ = fmt.Fprintf(w, "claude-clean: deleted %d item(s), %s\n", len(result.Deleted), humanBytes(result.DeletedBytes))
		for _, step := range result.Deleted {
			_, _ = fmt.Fprintf(w, "  %s\n", stepTarget(step))
		}
		_, _ = fmt.Fprintln(w, "those items are gone; there is no restore")
	} else if len(result.Plan.Guided) == 0 {
		_, _ = fmt.Fprintln(w, "claude-clean: nothing to clean in this layer")
	}
	printPendingBrowsers(w, result.Plan.Guided)
	for _, step := range result.Deleted {
		if step.Kind == claudeclean.KindCredential || step.Kind == claudeclean.KindCredentialFile {
			_, _ = fmt.Fprintf(w, "  %s was deleted; sign in again\n", stepTarget(step))
		}
	}
}

func printClaudeApplyFailure(w io.Writer, result app.ClaudeApplyResult, failure *app.ClaudeApplyFailure) {
	_, _ = fmt.Fprintf(w, "process check: %s\n", result.ProcessCheck)
	_, _ = fmt.Fprintf(w, "completed (%d item(s), cannot be restored):\n", len(result.Deleted))
	for _, step := range result.Deleted {
		_, _ = fmt.Fprintf(w, "  %s\n", claudeStepLine(step))
	}
	_, _ = fmt.Fprintf(w, "failed (the step may have made partial changes):\n  %s\n", claudeStepLine(failure.Step))
	_, _ = fmt.Fprintf(w, "unexecuted (%d item(s)):\n", len(failure.Unexecuted))
	for _, step := range failure.Unexecuted {
		_, _ = fmt.Fprintf(w, "  %s\n", claudeStepLine(step))
	}
	printPendingBrowsers(w, result.Plan.Guided)
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
