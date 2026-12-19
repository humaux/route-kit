package claudeclean

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func stepPaths(p Plan) []string {
	if len(p.Steps) == 0 {
		return nil
	}
	out := make([]string, 0, len(p.Steps))
	for _, s := range p.Steps {
		out = append(out, s.Path)
	}
	return out
}

func TestNewPlanLevelFilter(t *testing.T) {
	entries := []Entry{
		{Path: "~/.claude/cache", Level: LevelLow, Kind: KindDir, Bytes: 10},
		{Path: "~/.claude/history.jsonl", Level: LevelMedium, Kind: KindFile, Bytes: 20},
		{Path: "~/.claude.json", Level: LevelHigh, Kind: KindJSONField, Field: "userID", Bytes: 1},
		{Path: "Claude Code-credentials", Level: LevelHigh, Kind: KindCredential},
	}
	tests := []struct {
		name string
		inv  Inventory
		lvl  Level
		want []string
	}{
		{
			name: "all keeps every layer in order",
			inv:  Inventory{Entries: entries},
			lvl:  LevelAll,
			want: []string{"~/.claude/cache", "~/.claude/history.jsonl", "~/.claude.json", "Claude Code-credentials"},
		},
		{
			name: "low keeps only regenerable data",
			inv:  Inventory{Entries: entries},
			lvl:  LevelLow,
			want: []string{"~/.claude/cache"},
		},
		{
			name: "medium keeps only records",
			inv:  Inventory{Entries: entries},
			lvl:  LevelMedium,
			want: []string{"~/.claude/history.jsonl"},
		},
		{
			name: "high keeps identity and credentials, credential last",
			inv:  Inventory{Entries: entries},
			lvl:  LevelHigh,
			want: []string{"~/.claude.json", "Claude Code-credentials"},
		},
		{
			name: "a layer with no matching entries yields no steps",
			inv:  Inventory{Entries: entries[:1]},
			lvl:  LevelMedium,
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewPlan(tt.inv, tt.lvl)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if !reflect.DeepEqual(stepPaths(got), tt.want) {
				t.Fatalf("steps = %v, want %v", stepPaths(got), tt.want)
			}
		})
	}
}

func TestNewPlanOrder(t *testing.T) {
	inv := Inventory{Entries: []Entry{
		{Path: "~/.claude.json", Level: LevelHigh, Kind: KindJSONField, Field: "userID"},
		{Path: "Claude Code-credentials", Level: LevelHigh, Kind: KindCredential},
		{Path: "~/.claude/plans", Level: LevelMedium, Kind: KindDir},
		{Path: "~/.claude/cache", Level: LevelLow, Kind: KindDir},
		{Path: "~/.claude/backups", Level: LevelHigh, Kind: KindDir},
		{Path: "~/.claude/history.jsonl", Level: LevelMedium, Kind: KindFile},
	}}
	want := []string{
		"~/.claude/cache",
		"~/.claude/history.jsonl",
		"~/.claude/plans",
		"~/.claude/backups",
		"~/.claude.json",
		"Claude Code-credentials",
	}
	got, err := NewPlan(inv, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !reflect.DeepEqual(stepPaths(got), want) {
		t.Fatalf("steps = %v, want %v", stepPaths(got), want)
	}
}

func TestNewPlanConfirmFlag(t *testing.T) {
	entries := []Entry{
		{Path: "~/.claude/cache", Level: LevelLow, Kind: KindDir},
		{Path: "~/.claude/history.jsonl", Level: LevelMedium, Kind: KindFile},
		{Path: "~/.claude.json", Level: LevelHigh, Kind: KindJSONField, Field: "machineID"},
	}
	tests := []struct {
		name     string
		lvl      Level
		confirm  []bool
		requires bool
	}{
		{name: "all confirms every step", lvl: LevelAll, confirm: []bool{true, true, true}, requires: true},
		{name: "low needs confirmation too", lvl: LevelLow, confirm: []bool{true}, requires: true},
		{name: "medium needs confirmation too", lvl: LevelMedium, confirm: []bool{true}, requires: true},
		{name: "high needs confirmation", lvl: LevelHigh, confirm: []bool{true}, requires: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewPlan(Inventory{Entries: entries}, tt.lvl)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			for i, want := range tt.confirm {
				if got.Steps[i].Confirm != want {
					t.Fatalf("step %d (%s) confirm = %v, want %v", i, got.Steps[i].Path, got.Steps[i].Confirm, want)
				}
			}
			if got.RequiresConfirm != tt.requires {
				t.Fatalf("RequiresConfirm = %v, want %v", got.RequiresConfirm, tt.requires)
			}
		})
	}
}

func TestNewPlanProtectedOverlap(t *testing.T) {
	protected := []string{
		"~/.claude/settings.json",
		"~/.claude/skills",
		"~/.claude/plugins",
		"~/.claude/projects/*/memory",
		"/Applications/Claude.app",
	}
	tests := []struct {
		name    string
		path    string
		wantErr bool
	}{
		{name: "cleaning a protected directory is refused", path: "~/.claude/skills", wantErr: true},
		{name: "a child of a protected directory is refused", path: "~/.claude/skills/foo/SKILL.md", wantErr: true},
		{name: "project memory is refused through the wildcard", path: "~/.claude/projects/p1/memory/notes.md", wantErr: true},
		{name: "project transcripts are allowed next to the wildcard memory", path: "~/.claude/projects/p1/transcript.jsonl"},
		{name: "a sibling file with a longer name is allowed", path: "~/.claude/settings.json.bak"},
		{name: "the desktop app bundle is refused", path: "/Applications/Claude.app/Contents/MacOS/Claude", wantErr: true},
		{name: "an unrelated cache path is allowed", path: "~/.claude/cache"},
		{name: "the official skills trash is allowed inside the protected skills directory", path: "~/.claude/skills/.trash"},
		{name: "a moved config root keeps the same trash exception", path: "~/.claude-alt/skills/.trash"},
		{name: "another child of skills stays refused", path: "~/.claude/skills/.trash-backup", wantErr: true},
		{name: "a set-aside plugin record is allowed", path: "~/.claude/plugins/installed_plugins.set-aside.2026-12-19.abcd.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := Inventory{
				Entries:   []Entry{{Path: tt.path, Level: LevelLow, Kind: KindDir}},
				Protected: protected,
			}
			_, err := NewPlan(inv, LevelAll)
			if tt.wantErr {
				if !errors.Is(err, ErrProtectedOverlap) {
					t.Fatalf("err = %v, want %v", err, ErrProtectedOverlap)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
		})
	}
}

func TestNewPlanBrowserGuidedOnly(t *testing.T) {
	inv := Inventory{
		Browsers: []BrowserTarget{
			{
				Browser:     "Chrome",
				DataPath:    "~/Library/Application Support/Google/Chrome",
				SettingsURL: "chrome://settings/content/all",
				Profiles:    []string{"Default", "Profile 1"},
			},
			{
				Browser:  "Firefox",
				DataPath: "~/Library/Application Support/Firefox",
				MenuPath: "Settings > Privacy & Security",
			},
		},
		Domains: []string{"claude.ai", "anthropic.com"},
	}
	plan, err := NewPlan(inv, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(plan.Steps) != 0 {
		t.Fatalf("browser entries must not become executable steps, got %d", len(plan.Steps))
	}
	if len(plan.Guided) != 2 {
		t.Fatalf("guided steps = %d, want one per profile (2)", len(plan.Guided))
	}
	if plan.Guided[0].Browser != "Chrome" || plan.Guided[0].Profile != "Default" {
		t.Fatalf("first guided step = %+v", plan.Guided[0])
	}
	if plan.Guided[1].Profile != "Profile 1" {
		t.Fatalf("second guided step profile = %q", plan.Guided[1].Profile)
	}
	if want := []string{"anthropic.com", "claude.ai"}; !reflect.DeepEqual(plan.Guided[0].Domains, want) {
		t.Fatalf("domains = %v, want %v", plan.Guided[0].Domains, want)
	}
	if plan.RequiresConfirm {
		t.Fatalf("guided steps must never require the CONFIRM prompt")
	}
	if plan.Empty() {
		t.Fatalf("a plan with guided steps is not empty")
	}

	for _, lvl := range []Level{LevelLow, LevelMedium} {
		partial, err := NewPlan(inv, lvl)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(partial.Guided) != 0 {
			t.Fatalf("%s must not hand out browser sign-out steps, got %d", lvl, len(partial.Guided))
		}
	}
}

func TestNewPlanRejects(t *testing.T) {
	tests := []struct {
		name    string
		inv     Inventory
		lvl     Level
		wantErr error
	}{
		{
			name:    "a browser entry must not be passed as an executable entry",
			inv:     Inventory{Entries: []Entry{{Path: "~/Library/Safari", Level: LevelHigh, Kind: KindBrowserProfile}}},
			lvl:     LevelAll,
			wantErr: ErrBrowserIsGuidedOnly,
		},
		{
			name:    "a credential outside the high layer is refused",
			inv:     Inventory{Entries: []Entry{{Path: "Claude Code-credentials", Level: LevelLow, Kind: KindCredential}}},
			lvl:     LevelAll,
			wantErr: ErrCredentialOutsideHigh,
		},
		{
			name: "a duplicate entry is refused",
			inv: Inventory{Entries: []Entry{
				{Path: "~/.claude/cache", Level: LevelLow, Kind: KindDir},
				{Path: "~/.claude/cache", Level: LevelLow, Kind: KindDir},
			}},
			lvl:     LevelAll,
			wantErr: ErrDuplicateEntry,
		},
		{
			name:    "an empty path is refused",
			inv:     Inventory{Entries: []Entry{{Level: LevelLow, Kind: KindDir}}},
			lvl:     LevelAll,
			wantErr: ErrInvalidEntry,
		},
		{
			name:    "a negative size is refused",
			inv:     Inventory{Entries: []Entry{{Path: "~/.claude/cache", Level: LevelLow, Kind: KindDir, Bytes: -1}}},
			lvl:     LevelAll,
			wantErr: ErrInvalidEntry,
		},
		{
			name:    "an entry must belong to a concrete layer",
			inv:     Inventory{Entries: []Entry{{Path: "~/.claude/cache", Level: LevelAll, Kind: KindDir}}},
			lvl:     LevelAll,
			wantErr: ErrInvalidEntry,
		},
		{
			name:    "a json-field entry without a field is refused",
			inv:     Inventory{Entries: []Entry{{Path: "~/.claude.json", Level: LevelHigh, Kind: KindJSONField}}},
			lvl:     LevelAll,
			wantErr: ErrInvalidEntry,
		},
		{
			name:    "an unknown kind is refused",
			inv:     Inventory{Entries: []Entry{{Path: "~/.claude/cache", Level: LevelLow, Kind: Kind(99)}}},
			lvl:     LevelAll,
			wantErr: ErrInvalidKind,
		},
		{
			name:    "an unknown level argument is refused",
			inv:     Inventory{},
			lvl:     Level(99),
			wantErr: ErrInvalidLevel,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewPlan(tt.inv, tt.lvl)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewPlanBytes(t *testing.T) {
	entries := []Entry{
		{Path: "~/.claude/cache", Level: LevelLow, Kind: KindDir, Bytes: 100},
		{Path: "~/Library/Application Support/Claude", Level: LevelHigh, Kind: KindDir, Bytes: 2_000_000, CoworkBytes: 2_000_000},
		{Path: "~/.claude.json", Level: LevelHigh, Kind: KindJSONField, Field: "userID", Bytes: 5},
	}
	all, err := NewPlan(Inventory{Entries: entries}, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if all.TotalBytes != 2_000_105 {
		t.Fatalf("TotalBytes = %d, want 2000105", all.TotalBytes)
	}
	if all.CoworkBytes != 2_000_000 {
		t.Fatalf("CoworkBytes = %d, want 2000000", all.CoworkBytes)
	}
	low, err := NewPlan(Inventory{Entries: entries}, LevelLow)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if low.TotalBytes != 100 || low.CoworkBytes != 0 {
		t.Fatalf("low TotalBytes = %d, CoworkBytes = %d", low.TotalBytes, low.CoworkBytes)
	}
}

func TestNewPlanCredentialIsIrreversible(t *testing.T) {
	plan, err := NewPlan(Inventory{Entries: []Entry{
		{Path: "Claude Code-credentials", Level: LevelHigh, Kind: KindCredential},
	}}, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(plan.Steps) != 1 {
		t.Fatalf("steps = %d, want 1", len(plan.Steps))
	}
	step := plan.Steps[0]
	if step.Action != ActionDeleteCredential {
		t.Fatalf("action = %s, want %s", step.Action, ActionDeleteCredential)
	}
	if !plan.Irreversible {
		t.Fatalf("a credential plan must be marked irreversible")
	}
	if !step.Confirm {
		t.Fatalf("a credential step must require the CONFIRM prompt")
	}
}

func TestNewPlanUnrecognizedIsSorted(t *testing.T) {
	plan, err := NewPlan(Inventory{Unrecognized: []string{"~/.claude/zeta", "~/.claude/alpha"}}, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if want := []string{"~/.claude/alpha", "~/.claude/zeta"}; !reflect.DeepEqual(plan.Unrecognized, want) {
		t.Fatalf("unrecognized = %v, want %v", plan.Unrecognized, want)
	}
}

func TestNewPlanPrunesAJSONObject(t *testing.T) {
	plan, err := NewPlan(Inventory{
		Entries: []Entry{{
			Path:      "~/.claude.json",
			Level:     LevelMedium,
			Kind:      KindJSONSubfield,
			Field:     "projects",
			Subfields: []string{"mcpServers", "mcpContextUris"},
		}},
		JSONReports: []JSONReport{{
			Path:    "~/.claude.json",
			Field:   "projects",
			Level:   LevelMedium,
			Kept:    3,
			Removed: 2,
			NewKeys: []string{"zeta", "alpha"},
		}},
	}, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(plan.Steps) != 1 {
		t.Fatalf("steps = %d, want 1", len(plan.Steps))
	}
	step := plan.Steps[0]
	if step.Action != ActionPruneJSONObject {
		t.Fatalf("action = %s, want %s", step.Action, ActionPruneJSONObject)
	}
	if !plan.Irreversible {
		t.Fatalf("every plan is irreversible now")
	}
	if !step.Confirm {
		t.Fatalf("a medium-layer step must require CONFIRM too")
	}
	if want := []string{"mcpServers", "mcpContextUris"}; !reflect.DeepEqual(step.Subfields, want) {
		t.Fatalf("subfields = %v, want %v", step.Subfields, want)
	}
	if len(plan.JSONReports) != 1 {
		t.Fatalf("reports = %v", plan.JSONReports)
	}
	report := plan.JSONReports[0]
	if report.Kept != 3 || report.Removed != 2 {
		t.Fatalf("report = %+v", report)
	}
	if want := []string{"alpha", "zeta"}; !reflect.DeepEqual(report.NewKeys, want) {
		t.Fatalf("new keys = %v, want %v", report.NewKeys, want)
	}
}

func TestNewPlanFiltersJSONReportsByLevel(t *testing.T) {
	inv := Inventory{JSONReports: []JSONReport{{Path: "~/.claude.json", Field: "projects", Level: LevelMedium, Kept: 1, Removed: 1}}}
	medium, err := NewPlan(inv, LevelMedium)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(medium.JSONReports) != 1 {
		t.Fatalf("medium reports = %v", medium.JSONReports)
	}
	high, err := NewPlan(inv, LevelHigh)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(high.JSONReports) != 0 {
		t.Fatalf("high reports = %v, want none", high.JSONReports)
	}
}

func TestNewPlanNotesTheMemoryCleanup(t *testing.T) {
	plan, err := NewPlan(Inventory{Entries: []Entry{
		{Path: "~/.claude/projects/demo/memory", Level: LevelMedium, Kind: KindDir},
	}}, LevelMedium)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(plan.Notes) != 1 || !strings.Contains(plan.Notes[0], "forget") {
		t.Fatalf("notes = %v", plan.Notes)
	}
	quiet, err := NewPlan(Inventory{Entries: []Entry{
		{Path: "~/.claude/cache", Level: LevelLow, Kind: KindDir},
	}}, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(quiet.Notes) != 0 {
		t.Fatalf("notes = %v, want none", quiet.Notes)
	}
	if quiet.Notes == nil {
		t.Fatalf("notes must be an empty list, not nil")
	}
}

func TestNewPlanRejectsJSONKeepAsAStep(t *testing.T) {
	_, err := NewPlan(Inventory{Entries: []Entry{
		{Path: "~/.claude.json", Level: LevelMedium, Kind: KindJSONKeep, Field: "mcpServers"},
	}}, LevelAll)
	if !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("err = %v, want %v", err, ErrInvalidEntry)
	}
}

func TestNewPlanRejectsSubfieldWithoutKeepList(t *testing.T) {
	_, err := NewPlan(Inventory{Entries: []Entry{
		{Path: "~/.claude.json", Level: LevelMedium, Kind: KindJSONSubfield, Field: "projects"},
	}}, LevelAll)
	if !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("err = %v, want %v", err, ErrInvalidEntry)
	}
}

func TestNewPlanEmpty(t *testing.T) {
	plan, err := NewPlan(Inventory{}, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !plan.Empty() {
		t.Fatalf("an inventory with nothing to do must produce an empty plan")
	}
	if len(plan.Steps) != 0 || len(plan.Guided) != 0 {
		t.Fatalf("steps = %d, guided = %d", len(plan.Steps), len(plan.Guided))
	}
}

func TestNewPlanIsDeterministic(t *testing.T) {
	inv := Inventory{
		Entries: []Entry{
			{Path: "~/.claude/plans", Level: LevelMedium, Kind: KindDir},
			{Path: "~/.claude/tasks", Level: LevelMedium, Kind: KindDir},
			{Path: "~/.claude.json", Level: LevelHigh, Kind: KindJSONField, Field: "userID"},
			{Path: "~/.claude.json", Level: LevelHigh, Kind: KindJSONField, Field: "machineID"},
			{Path: "~/.claude/cache", Level: LevelLow, Kind: KindDir},
		},
		Browsers:     []BrowserTarget{{Browser: "Chrome", Profiles: []string{"Default"}}},
		Domains:      []string{"claude.ai"},
		Unrecognized: []string{"b", "a"},
	}
	first, err := NewPlan(inv, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	for i := 0; i < 5; i++ {
		again, err := NewPlan(inv, LevelAll)
		if err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if !reflect.DeepEqual(again, first) {
			t.Fatalf("plan is not deterministic on run %d", i)
		}
	}
	paths := stepPaths(first)
	want := []string{"~/.claude/cache", "~/.claude/plans", "~/.claude/tasks", "~/.claude.json", "~/.claude.json"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("steps = %v, want %v", paths, want)
	}
	if first.Steps[3].Field != "machineID" || first.Steps[4].Field != "userID" {
		t.Fatalf("json fields are not ordered by name: %q then %q", first.Steps[3].Field, first.Steps[4].Field)
	}
}

func TestNewPlanDoesNotAliasInput(t *testing.T) {
	domains := []string{"claude.ai", "anthropic.com"}
	profiles := []string{"Default"}
	inv := Inventory{
		Browsers: []BrowserTarget{{Browser: "Chrome", Profiles: profiles}},
		Domains:  domains,
	}
	plan, err := NewPlan(inv, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	plan.Guided[0].Domains[0] = "changed"
	plan.Browsers[0].Profiles[0] = "changed"
	if domains[0] != "claude.ai" || profiles[0] != "Default" {
		t.Fatalf("plan aliases the caller's slices")
	}
}

func TestNewPlanCarriesRootAndWarnings(t *testing.T) {
	inv := Inventory{
		Root:     ConfigRoot{Path: "~/.claude-work", Source: RootFlag},
		Warnings: []string{"keychain entry left alone"},
	}
	plan, err := NewPlan(inv, LevelAll)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if plan.Root != inv.Root {
		t.Fatalf("root = %+v, want %+v", plan.Root, inv.Root)
	}
	if !reflect.DeepEqual(plan.Warnings, inv.Warnings) {
		t.Fatalf("warnings = %v, want %v", plan.Warnings, inv.Warnings)
	}
	if plan.Warnings == nil {
		t.Fatalf("warnings must be an empty list, not nil")
	}
}

func TestNewPlanCredentialFileIsIrreversible(t *testing.T) {
	plan, err := NewPlan(Inventory{Entries: []Entry{
		{Path: "~/.claude/.credentials.json", Resolved: "/h/.claude/.credentials.json", Level: LevelHigh, Kind: KindCredentialFile},
	}}, LevelHigh)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(plan.Steps) != 1 {
		t.Fatalf("steps = %d, want 1", len(plan.Steps))
	}
	step := plan.Steps[0]
	if step.Action != ActionDeleteCredential {
		t.Fatalf("action = %s, want %s", step.Action, ActionDeleteCredential)
	}
	if !plan.Irreversible {
		t.Fatalf("a credential file must not be restorable")
	}
	if !step.Confirm {
		t.Fatalf("a credential file must require the CONFIRM prompt")
	}
}

func TestNewPlanRejectsCredentialFileOutsideHigh(t *testing.T) {
	_, err := NewPlan(Inventory{Entries: []Entry{
		{Path: "~/.claude/.credentials.json", Level: LevelMedium, Kind: KindCredentialFile},
	}}, LevelAll)
	if !errors.Is(err, ErrCredentialOutsideHigh) {
		t.Fatalf("err = %v, want %v", err, ErrCredentialOutsideHigh)
	}
}
