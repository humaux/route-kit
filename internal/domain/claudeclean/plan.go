package claudeclean

import (
	"fmt"
	"sort"
	"strings"
)

type Entry struct {
	Path         string   `json:"path"`
	Resolved     string   `json:"resolved"`
	Level        Level    `json:"level"`
	Kind         Kind     `json:"kind"`
	Field        string   `json:"field,omitempty"`
	Subfields    []string `json:"subfields,omitempty"`
	Bytes        int64    `json:"bytes"`
	CoworkBytes  int64    `json:"cowork_bytes"`
	LegacyBackup bool     `json:"old_backup,omitempty"`
	Scratch      bool     `json:"-"`
}

type JSONReport struct {
	Path    string   `json:"path"`
	Field   string   `json:"field,omitempty"`
	Level   Level    `json:"level"`
	Kept    int      `json:"kept"`
	Removed int      `json:"removed"`
	NewKeys []string `json:"new_keys"`
}

type BrowserTarget struct {
	Browser     string   `json:"browser"`
	DataPath    string   `json:"data_path"`
	SettingsURL string   `json:"settings_url"`
	MenuPath    string   `json:"menu_path"`
	Profiles    []string `json:"profiles"`
}

type ConfigRoot struct {
	Path   string     `json:"path"`
	Source RootSource `json:"source"`
}

type Inventory struct {
	Root         ConfigRoot      `json:"root"`
	Entries      []Entry         `json:"entries"`
	Protected    []string        `json:"protected"`
	Browsers     []BrowserTarget `json:"browsers"`
	Domains      []string        `json:"domains"`
	Unrecognized []string        `json:"unrecognized"`
	JSONReports  []JSONReport    `json:"json_reports"`
	Warnings     []string        `json:"warnings"`
}

type Step struct {
	Action       Action   `json:"action"`
	Kind         Kind     `json:"kind"`
	Level        Level    `json:"level"`
	Path         string   `json:"path"`
	Resolved     string   `json:"resolved"`
	Field        string   `json:"field,omitempty"`
	Subfields    []string `json:"subfields,omitempty"`
	Bytes        int64    `json:"bytes"`
	CoworkBytes  int64    `json:"cowork_bytes"`
	Confirm      bool     `json:"confirm"`
	LegacyBackup bool     `json:"old_backup,omitempty"`
	Scratch      bool     `json:"-"`
}

type GuidedStep struct {
	Browser     string   `json:"browser"`
	Profile     string   `json:"profile"`
	DataPath    string   `json:"data_path"`
	SettingsURL string   `json:"settings_url"`
	MenuPath    string   `json:"menu_path"`
	Domains     []string `json:"domains"`
}

type Plan struct {
	Level           Level           `json:"level"`
	Root            ConfigRoot      `json:"root"`
	Steps           []Step          `json:"steps"`
	Guided          []GuidedStep    `json:"guided"`
	Browsers        []BrowserTarget `json:"browsers"`
	Unrecognized    []string        `json:"unrecognized"`
	JSONReports     []JSONReport    `json:"json_reports"`
	Notes           []string        `json:"notes"`
	Warnings        []string        `json:"warnings"`
	TotalBytes      int64           `json:"total_bytes"`
	CoworkBytes     int64           `json:"cowork_bytes"`
	LegacyBytes     int64           `json:"old_backup_bytes"`
	Irreversible    bool            `json:"irreversible"`
	RequiresConfirm bool            `json:"requires_confirm"`
}

func (p Plan) Empty() bool {
	return len(p.Steps) == 0 && len(p.Guided) == 0
}

func NewPlan(inv Inventory, level Level) (Plan, error) {
	if level < LevelAll || level > LevelHigh {
		return Plan{}, fmt.Errorf("%w: %d", ErrInvalidLevel, int(level))
	}

	seen := make(map[string]struct{}, len(inv.Entries))
	for _, e := range inv.Entries {
		if err := validateEntry(e); err != nil {
			return Plan{}, err
		}
		if e.Kind == KindBrowserProfile {
			return Plan{}, fmt.Errorf("%w: %s", ErrBrowserIsGuidedOnly, e.Path)
		}
		if p := firstOverlap(e.Path, inv.Protected); p != "" {
			return Plan{}, fmt.Errorf("%w: %s overlaps %s", ErrProtectedOverlap, e.Path, p)
		}
		key := e.Path + "\x00" + e.Field
		if _, ok := seen[key]; ok {
			return Plan{}, fmt.Errorf("%w: %s", ErrDuplicateEntry, e.Path)
		}
		seen[key] = struct{}{}
	}

	plan := Plan{
		Level:        level,
		Root:         inv.Root,
		Steps:        make([]Step, 0, len(inv.Entries)),
		Guided:       make([]GuidedStep, 0, len(inv.Browsers)),
		Browsers:     copyBrowsers(inv.Browsers),
		Unrecognized: sortedCopy(inv.Unrecognized),
		JSONReports:  []JSONReport{},
		Notes:        []string{},
		Warnings:     append([]string{}, inv.Warnings...),
		Irreversible: true,
	}

	for _, e := range inv.Entries {
		if level != LevelAll && e.Level != level {
			continue
		}
		action, err := actionFor(e)
		if err != nil {
			return Plan{}, err
		}
		step := Step{
			Action:       action,
			Kind:         e.Kind,
			Level:        e.Level,
			Path:         e.Path,
			Resolved:     e.Resolved,
			Field:        e.Field,
			Subfields:    append([]string(nil), e.Subfields...),
			Bytes:        e.Bytes,
			CoworkBytes:  e.CoworkBytes,
			Confirm:      true,
			LegacyBackup: e.LegacyBackup,
			Scratch:      e.Scratch,
		}
		plan.Steps = append(plan.Steps, step)
		plan.TotalBytes += e.Bytes
		plan.CoworkBytes += e.CoworkBytes
		if e.LegacyBackup {
			plan.LegacyBytes += e.Bytes
		}
	}
	plan.RequiresConfirm = len(plan.Steps) > 0

	for _, r := range inv.JSONReports {
		if level != LevelAll && r.Level != level {
			continue
		}
		report := r
		report.NewKeys = sortedCopy(r.NewKeys)
		plan.JSONReports = append(plan.JSONReports, report)
	}
	sort.SliceStable(plan.JSONReports, func(i, j int) bool {
		if plan.JSONReports[i].Path != plan.JSONReports[j].Path {
			return plan.JSONReports[i].Path < plan.JSONReports[j].Path
		}
		return plan.JSONReports[i].Field < plan.JSONReports[j].Field
	})

	sort.SliceStable(plan.Steps, func(i, j int) bool { return stepLess(plan.Steps[i], plan.Steps[j]) })

	if memoryIsCleaned(plan.Steps) {
		plan.Notes = append(plan.Notes, "cleaning the memory directories makes Claude forget the project notes it wrote")
	}

	if level == LevelAll || level == LevelHigh {
		for _, b := range inv.Browsers {
			for _, profile := range b.Profiles {
				plan.Guided = append(plan.Guided, GuidedStep{
					Browser:     b.Browser,
					Profile:     profile,
					DataPath:    b.DataPath,
					SettingsURL: b.SettingsURL,
					MenuPath:    b.MenuPath,
					Domains:     sortedCopy(inv.Domains),
				})
			}
		}
	}

	return plan, nil
}

func memoryIsCleaned(steps []Step) bool {
	for _, s := range steps {
		if strings.HasSuffix(s.Path, "/memory") || strings.HasSuffix(s.Path, "/agent-memory") || strings.HasSuffix(s.Path, "/projects") {
			return true
		}
	}
	return false
}

func validateEntry(e Entry) error {
	if e.Path == "" {
		return fmt.Errorf("%w: empty path", ErrInvalidEntry)
	}
	if e.Bytes < 0 {
		return fmt.Errorf("%w: %s has negative size", ErrInvalidEntry, e.Path)
	}
	if !validLevel(e.Level) {
		return fmt.Errorf("%w: %s has level %s", ErrInvalidEntry, e.Path, e.Level)
	}
	if !validKind(e.Kind) {
		return fmt.Errorf("%w: %s has kind %s", ErrInvalidKind, e.Path, e.Kind)
	}
	if e.Kind == KindJSONField && e.Field == "" {
		return fmt.Errorf("%w: %s has no field", ErrInvalidEntry, e.Path)
	}
	if e.Kind == KindJSONSubfield && (e.Field == "" || len(e.Subfields) == 0) {
		return fmt.Errorf("%w: %s needs a field and the subfields to keep", ErrInvalidEntry, e.Path)
	}
	if e.Kind == KindJSONKeep {
		return fmt.Errorf("%w: %s is on the keep list and must not become a step", ErrInvalidEntry, e.Path)
	}
	if (e.Kind == KindCredential || e.Kind == KindCredentialFile) && e.Level != LevelHigh {
		return fmt.Errorf("%w: %s is %s", ErrCredentialOutsideHigh, e.Path, e.Level)
	}
	return nil
}

func validLevel(l Level) bool {
	switch l {
	case LevelLow, LevelMedium, LevelHigh:
		return true
	case LevelAll:
		return false
	}
	return false
}

func validKind(k Kind) bool {
	switch k {
	case KindDir, KindFile, KindFileGlob, KindJSONField, KindJSONSubfield, KindJSONKeep, KindCredential, KindCredentialFile, KindBrowserProfile:
		return true
	}
	return false
}

func actionFor(e Entry) (Action, error) {
	switch e.Kind {
	case KindDir, KindFile, KindFileGlob:
		return ActionDelete, nil
	case KindJSONField:
		return ActionRemoveJSONField, nil
	case KindJSONSubfield:
		return ActionPruneJSONObject, nil
	case KindJSONKeep:
		return 0, fmt.Errorf("%w: %s is on the keep list", ErrInvalidEntry, e.Path)
	case KindCredential, KindCredentialFile:
		return ActionDeleteCredential, nil
	case KindBrowserProfile:
		return 0, fmt.Errorf("%w: %s", ErrBrowserIsGuidedOnly, e.Path)
	}
	return 0, fmt.Errorf("%w: %s has kind %s", ErrInvalidKind, e.Path, e.Kind)
}

func stepLess(a, b Step) bool {
	if ra, rb := rank(a), rank(b); ra != rb {
		return ra < rb
	}
	if a.Path != b.Path {
		return a.Path < b.Path
	}
	return a.Field < b.Field
}

func rank(s Step) int {
	return 10*levelRank(s.Level) + actionRank(s.Action)
}

func levelRank(l Level) int {
	switch l {
	case LevelLow:
		return 0
	case LevelMedium:
		return 1
	case LevelHigh:
		return 2
	case LevelAll:
		return 3
	}
	return 3
}

func actionRank(a Action) int {
	switch a {
	case ActionDelete:
		return 0
	case ActionRemoveJSONField:
		return 1
	case ActionPruneJSONObject:
		return 2
	case ActionDeleteCredential:
		return 3
	}
	return 4
}

func firstOverlap(path string, protected []string) string {
	for _, p := range protected {
		if p == "" {
			continue
		}
		if overlaps(path, p) && !allowedInsideProtected(path) {
			return p
		}
	}
	return ""
}

// allowedInsideProtected permits only the official leftovers Claude Code writes
// inside an otherwise protected skills or plugins directory.
func allowedInsideProtected(path string) bool {
	p := strings.ReplaceAll(path, "\\", "/")
	for _, suffix := range []string{"/skills/.trash", "/plugins/.trash", "/plugins/data/.set-aside"} {
		if strings.HasSuffix(p, suffix) || strings.Contains(p, suffix+"/") {
			return true
		}
	}
	slash := strings.LastIndex(p, "/")
	if slash < 0 || !strings.HasSuffix(p[:slash], "/plugins") {
		return false
	}
	name := p[slash+1:]
	if name == "installed_plugins.set-aside.*.json" || name == "installed_plugins.unreadable.*.kept" {
		return true
	}
	return (strings.HasPrefix(name, "installed_plugins.set-aside.") && strings.HasSuffix(name, ".json")) ||
		(strings.HasPrefix(name, "installed_plugins.unreadable.") && strings.HasSuffix(name, ".kept"))
}

func overlaps(a, b string) bool {
	sa := segments(a)
	sb := segments(b)
	n := len(sa)
	if len(sb) < n {
		n = len(sb)
	}
	for i := 0; i < n; i++ {
		if sa[i] == "*" || sb[i] == "*" {
			continue
		}
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}

func segments(p string) []string {
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, s := range parts {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func sortedCopy(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func copyBrowsers(in []BrowserTarget) []BrowserTarget {
	if len(in) == 0 {
		return []BrowserTarget{}
	}
	out := make([]BrowserTarget, len(in))
	for i, b := range in {
		b.Profiles = append([]string(nil), b.Profiles...)
		out[i] = b
	}
	return out
}
