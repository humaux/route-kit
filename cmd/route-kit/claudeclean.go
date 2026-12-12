package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/humaux/route-kit/data"
	cladapter "github.com/humaux/route-kit/internal/adapter/claudeclean"
	"github.com/humaux/route-kit/internal/adapter/system"
	"github.com/humaux/route-kit/internal/app"
	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/port"
)

var errFlagConflict = errors.New("claudeclean: conflicting flags")

type claudeFlags struct {
	level      *string
	dataSource fs.FS
	configDir  *string
	json       *bool
	apply      *bool
	yes        *bool
	backupDir  *string
	retainDays *int
	batch      *string
	skipCheck  *bool
	verbose    *bool
}

func newClaudeFlags(name string, args []string) claudeFlags {
	fs2 := flag.NewFlagSet(name, flag.ExitOnError)
	f := claudeFlags{
		level:      fs2.String("level", "all", "cleanup layer: low, medium, high or all"),
		dataSource: data.ClaudeClean,
		configDir:  fs2.String("config-dir", "", "Claude config directory (default: $CLAUDE_CONFIG_DIR, then ~/.claude)"),
		json:       fs2.Bool("json", false, "print the result as JSON"),
		apply:      fs2.Bool("apply", false, "execute the plan"),
		yes:        fs2.Bool("yes", false, "skip the CONFIRM prompt (non-interactive runs only)"),
		backupDir:  fs2.String("backup-dir", "", "backup root (default: <user config dir>/route-kit/claude-clean)"),
		retainDays: fs2.Int("retain-days", app.DefaultRetainDays, "days to keep a backup batch (minimum 1)"),
		batch:      fs2.String("backup", "", "backup batch directory"),
		skipCheck:  fs2.Bool("skip-process-check", false, "skip the process check when neither ps nor lsof can list processes (requires CONFIRM, cannot be combined with --yes)"),
		verbose:    fs2.Bool("verbose", false, "print every step instead of the summary"),
	}
	fs2.Func("data", "override the bundled cleanup manifests with files from this directory", func(dir string) error {
		if dir == "" {
			return errors.New("directory must not be empty")
		}
		f.dataSource = os.DirFS(dir)
		return nil
	})
	mustParse(fs2, args)
	return f
}

func runClaudeClean(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: route-kit claude-clean <plan|apply|restore|purge-backup> [flags]")
		os.Exit(2)
	}
	switch args[0] {
	case "plan":
		runClaudePlan(args[1:])
	case "apply":
		runClaudeApply(args[1:])
	case "restore":
		runClaudeRestore(args[1:])
	case "purge-backup":
		runClaudePurge(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "claude-clean: unknown subcommand %q\n", args[0])
		os.Exit(2)
	}
}

func runClaudePlan(args []string) {
	f := newClaudeFlags("claude-clean plan", args)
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
	ports, err := claudePorts(f.dataSource, root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean plan:", err)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	result, err := app.ClaudePlan(ctx, ports, claudeOptions(f, level, root))
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean plan:", err)
		os.Exit(1)
	}
	if *f.json {
		writeJSON(result)
		return
	}
	printClaudePlan(result, *f.verbose)
}

func runClaudeApply(args []string) {
	f := newClaudeFlags("claude-clean apply", args)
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
	ports, err := claudePorts(f.dataSource, root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean apply:", err)
		os.Exit(2)
	}
	opts := claudeOptions(f, level, root)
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
		printClaudePlan(result, *f.verbose)
		if *f.skipCheck {
			fmt.Println("process check: skipped (pass --skip-process-check only after quitting Claude Code and Claude Desktop)")
		}
		if !result.Plan.Empty() {
			fmt.Println()
			fmt.Println("dry run: nothing was moved (pass --apply to execute)")
		}
		return
	}

	result, err := app.ClaudeApply(ctx, ports, opts)
	if err != nil {
		for _, dir := range result.Purged {
			fmt.Fprintf(os.Stderr, "purged expired backup: %s\n", dir)
		}
		if result.BatchDir != "" {
			fmt.Fprintf(os.Stderr, "claude-clean apply: stopped after %d step(s); restore with:\n  route-kit claude-clean restore --backup %s\n",
				len(result.Done), result.BatchDir)
		}
		fmt.Fprintln(os.Stderr, "claude-clean apply:", err)
		if errors.Is(err, port.ErrProcessCheckUnavailable) {
			fmt.Fprintln(os.Stderr, "quit Claude Code and Claude Desktop first, then rerun with --skip-process-check from a terminal")
		}
		os.Exit(1)
	}
	if *f.json {
		writeJSON(result)
	} else {
		printClaudeApply(result)
	}
}

func validateClaudeFlags(f claudeFlags) error {
	if *f.skipCheck && *f.yes {
		return fmt.Errorf("%w: --skip-process-check cannot be combined with --yes", errFlagConflict)
	}
	return nil
}

func runClaudeRestore(args []string) {
	f := newClaudeFlags("claude-clean restore", args)
	root, err := claudeRoot(*f.configDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean restore:", err)
		os.Exit(2)
	}
	ports, err := claudePorts(f.dataSource, root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean restore:", err)
		os.Exit(2)
	}
	dir := *f.batch
	if dir == "" {
		dir, err = latestBatch(ports, *f.backupDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "claude-clean restore:", err)
			os.Exit(2)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	result, err := app.ClaudeRestore(ctx, ports, dir, time.Now())
	if err != nil {
		if len(result.Restored) > 0 {
			fmt.Fprintf(os.Stderr, "claude-clean restore: restored %d item(s) before the error; the batch is still at %s\n",
				len(result.Restored), result.BatchDir)
		}
		fmt.Fprintln(os.Stderr, "claude-clean restore:", err)
		os.Exit(1)
	}
	if *f.json {
		writeJSON(result)
		return
	}
	fmt.Printf("claude-clean: restored %d item(s) from %s\n", len(result.Restored), result.BatchDir)
	for _, item := range result.Skipped {
		fmt.Printf("  not restorable: %s (sign in again)\n", item.Path)
	}
}

func runClaudePurge(args []string) {
	f := newClaudeFlags("claude-clean purge-backup", args)
	configRoot, err := claudeRoot(*f.configDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean purge-backup:", err)
		os.Exit(2)
	}
	ports, err := claudePorts(f.dataSource, configRoot)
	if err != nil {
		fmt.Fprintln(os.Stderr, "claude-clean purge-backup:", err)
		os.Exit(2)
	}
	root := claudeBackupRoot(*f.backupDir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	var removed []string
	if *f.batch != "" {
		if !*f.apply {
			fmt.Printf("dry run: would delete %s (pass --apply to delete)\n", *f.batch)
			return
		}
		if err := ports.Backup.Remove(*f.batch); err != nil {
			fmt.Fprintln(os.Stderr, "claude-clean purge-backup:", err)
			os.Exit(1)
		}
		removed = []string{*f.batch}
	} else {
		var err error
		removed, err = app.ClaudePurgeBackup(ctx, ports, root, time.Now(), *f.apply)
		if err != nil {
			if *f.apply {
				for _, dir := range removed {
					fmt.Fprintf(os.Stderr, "claude-clean: removed %s\n", dir)
				}
			}
			fmt.Fprintln(os.Stderr, "claude-clean purge-backup:", err)
			os.Exit(1)
		}
		if !*f.apply && len(removed) > 0 {
			fmt.Printf("dry run: would delete %d expired batch(es) under %s (pass --apply to delete)\n", len(removed), root)
			for _, dir := range removed {
				fmt.Printf("  %s\n", dir)
			}
			return
		}
	}
	if len(removed) == 0 {
		fmt.Println("claude-clean: no expired backup batches")
		return
	}
	for _, dir := range removed {
		fmt.Printf("claude-clean: removed %s\n", dir)
	}
}

func claudePorts(source fs.FS, root claudeclean.ConfigRoot) (app.ClaudePorts, error) {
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
			Home:        home,
			ConfigDir:   root.Path,
			RootSource:  root.Source,
			GOOS:        runtime.GOOS,
			Data:        data,
			Credentials: credentials,
		},
		Mover:           cladapter.Mover{},
		JSON:            cladapter.JSONEditor{},
		Credentials:     credentials,
		CredentialFiles: cladapter.CredentialFileStore{},
		Processes:       processes,
		Backup:          cladapter.BackupStore{},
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

func claudeOptions(f claudeFlags, level claudeclean.Level, root claudeclean.ConfigRoot) app.ClaudeOptions {
	return app.ClaudeOptions{
		Level:      level,
		ConfigDir:  root.Path,
		BackupRoot: claudeBackupRoot(*f.backupDir),
		RetainDays: *f.retainDays,
		Now:        time.Now(),
	}
}

func claudeBackupRoot(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "route-kit", "claude-clean")
	}
	return filepath.Join(dir, "route-kit", "claude-clean")
}

func claudeConfirm(yes, skip bool) func(claudeclean.Plan) error {
	return func(plan claudeclean.Plan) error {
		if yes && !skip {
			return nil
		}
		info, err := os.Stdin.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice == 0 {
			if skip {
				return fmt.Errorf("%w: stdin is not a terminal, but --skip-process-check always needs CONFIRM typed in a terminal", app.ErrConfirmRequired)
			}
			return fmt.Errorf("%w: stdin is not a terminal, pass --yes to run non-interactively", app.ErrConfirmRequired)
		}
		if skip {
			fmt.Println("process check: skipped. Claude Code or Claude Desktop may still be running; quit both before continuing.")
		}
		if plan.RequiresConfirm {
			fmt.Printf("this removes %d high-layer item(s), including identity fields and login state.\n", countHigh(plan))
		}
		fmt.Print("type CONFIRM to continue: ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return err
		}
		if strings.TrimRight(line, "\r\n") != "CONFIRM" {
			return fmt.Errorf("%w: input did not match CONFIRM", app.ErrConfirmRequired)
		}
		return nil
	}
}

func countHigh(plan claudeclean.Plan) int {
	n := 0
	for _, step := range plan.Steps {
		if step.Confirm {
			n++
		}
	}
	return n
}

func latestBatch(ports app.ClaudePorts, root string) (string, error) {
	batches, err := ports.Backup.List(claudeBackupRoot(root))
	if err != nil {
		return "", err
	}
	if len(batches) == 0 {
		return "", fmt.Errorf("%w: no backup batch under %s", app.ErrBackupMissing, claudeBackupRoot(root))
	}
	sort.Slice(batches, func(i, j int) bool { return batches[i].CreatedAt.Before(batches[j].CreatedAt) })
	return batches[len(batches)-1].Dir, nil
}

func writeJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func printClaudePlan(result app.ClaudePlanResult, verbose bool) {
	plan := result.Plan
	fmt.Printf("claude-clean plan (level: %s)\n", plan.Level)
	fmt.Printf("config dir: %s (%s)\n", plan.Root.Path, rootSourceLabel(plan.Root.Source))
	if len(plan.Steps) == 0 {
		fmt.Println("nothing to clean in this layer")
	} else {
		printClaudeSummary(plan)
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
	if len(plan.Browsers) > 0 {
		fmt.Println("browsers (manual, the program never touches browser files):")
		for _, b := range plan.Browsers {
			fmt.Printf("  %s: %d profile(s) under %s\n", b.Browser, len(b.Profiles), b.DataPath)
		}
		for _, g := range plan.Guided {
			printGuided(g)
		}
		if len(plan.Guided) == 0 {
			fmt.Println("  no profile found, so there is nothing to clear by hand")
		} else {
			fmt.Println("  remove the Claude in Chrome extension if it is installed")
		}
		fmt.Println("  do not clear google.com or apple.com: that would sign you out of every Google or Apple service")
	}
	if len(plan.Warnings) > 0 {
		fmt.Println("manual, the program does not touch these:")
		for _, warning := range plan.Warnings {
			fmt.Printf("  %s\n", warning)
		}
	}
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
			fmt.Printf("  %-6s %-18s %10s  %s (%s)\n", step.Level, step.Action, humanBytes(step.Bytes), stepTarget(step), stepNote(step))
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
		return
	}
	fmt.Println("cleanupPeriodDays: not set in settings.json, so the client default applies")
}

func printClaudeSummary(plan claudeclean.Plan) {
	fmt.Printf("summary: %d item(s), %s\n", len(plan.Steps), humanBytes(plan.TotalBytes))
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
		fmt.Printf("  %-6s %3d item(s)  %10s\n", level, n, humanBytes(sizes[level]))
	}
	fmt.Printf("  cowork sessions and VM images: %s\n", humanBytes(plan.CoworkBytes))
}

func printGuided(g claudeclean.GuidedStep) {
	fmt.Printf("  - %s %s: sign out at claude.ai, then clear %s\n", g.Browser, g.Profile, strings.Join(g.Domains, ", "))
	if g.SettingsURL != "" {
		fmt.Printf("    address: %s\n", g.SettingsURL)
	}
	if g.MenuPath != "" {
		fmt.Printf("    menu: %s\n", g.MenuPath)
	}
}

func stepTarget(step claudeclean.Step) string {
	if step.Field != "" {
		return step.Path + " → " + step.Field
	}
	return step.Path
}

func itemTarget(item port.ClaudeBackupItem) string {
	if item.Field != "" {
		return item.Path + " → " + item.Field
	}
	return item.Path
}

func stepNote(step claudeclean.Step) string {
	note := "restorable"
	if !step.Restorable {
		note = "not restorable, sign in again"
	}
	if step.Confirm {
		note += ", needs CONFIRM"
	}
	return note
}

func printClaudeApply(result app.ClaudeApplyResult) {
	for _, dir := range result.Purged {
		fmt.Printf("purged expired backup: %s\n", dir)
	}
	if result.ProcessCheck != "" {
		fmt.Printf("process check: %s\n", result.ProcessCheck)
	}
	if result.BatchDir == "" {
		fmt.Println("claude-clean: nothing to clean in this layer")
	} else {
		fmt.Printf("claude-clean: moved %d item(s) into %s\n", len(result.Done), result.BatchDir)
		for _, item := range result.Done {
			if item.Backup == "" {
				fmt.Printf("  %s deleted, not backed up (sign in again)\n", itemTarget(item))
				continue
			}
			fmt.Printf("  %s -> %s\n", itemTarget(item), item.Backup)
		}
		fmt.Printf("backups expire after %d days and are removed on the next cleanup or explicit purge\n", result.RetainDays)
	}
	if len(result.Plan.Guided) > 0 {
		fmt.Println("still to do by hand (the program did not touch any browser):")
		for _, g := range result.Plan.Guided {
			printGuided(g)
		}
	}
	for _, step := range result.Plan.Steps {
		if !step.Restorable {
			fmt.Printf("  %s was deleted and cannot be restored: sign in again\n", stepTarget(step))
		}
	}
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
