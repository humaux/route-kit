package claudeclean

import (
	"fmt"
	"sort"
	"strings"
)

type Entry struct {
	Path        string
	Resolved    string
	Level       Level
	Kind        Kind
	Field       string
	Bytes       int64
	CoworkBytes int64
}

type BrowserTarget struct {
	Browser     string
	DataPath    string
	SettingsURL string
	MenuPath    string
	Profiles    []string
}

type Inventory struct {
	Entries      []Entry
	Protected    []string
	Browsers     []BrowserTarget
	Domains      []string
	Unrecognized []string
}

type Step struct {
	Action      Action
	Kind        Kind
	Level       Level
	Path        string
	Resolved    string
	Field       string
	Bytes       int64
	CoworkBytes int64
	Confirm     bool
	Restorable  bool
}

type GuidedStep struct {
	Browser     string
	Profile     string
	DataPath    string
	SettingsURL string
	MenuPath    string
	Domains     []string
}

type Plan struct {
	Level           Level
	Steps           []Step
	Guided          []GuidedStep
	Browsers        []BrowserTarget
	Unrecognized    []string
	TotalBytes      int64
	CoworkBytes     int64
	RequiresConfirm bool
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
		Browsers:     copyBrowsers(inv.Browsers),
		Unrecognized: sortedCopy(inv.Unrecognized),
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
			Action:      action,
			Kind:        e.Kind,
			Level:       e.Level,
			Path:        e.Path,
			Resolved:    e.Resolved,
			Field:       e.Field,
			Bytes:       e.Bytes,
			CoworkBytes: e.CoworkBytes,
			Confirm:     e.Level == LevelHigh,
			Restorable:  action.Reversible(),
		}
		plan.Steps = append(plan.Steps, step)
		plan.TotalBytes += e.Bytes
		plan.CoworkBytes += e.CoworkBytes
		if step.Confirm {
			plan.RequiresConfirm = true
		}
	}

	sort.SliceStable(plan.Steps, func(i, j int) bool { return stepLess(plan.Steps[i], plan.Steps[j]) })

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
	if e.Kind == KindCredential && e.Level != LevelHigh {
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
	case KindDir, KindFile, KindFileGlob, KindJSONField, KindCredential, KindBrowserProfile:
		return true
	}
	return false
}

func actionFor(e Entry) (Action, error) {
	switch e.Kind {
	case KindDir, KindFile, KindFileGlob:
		return ActionMove, nil
	case KindJSONField:
		return ActionRemoveJSONField, nil
	case KindCredential:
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
	case ActionMove:
		return 0
	case ActionRemoveJSONField:
		return 1
	case ActionDeleteCredential:
		return 2
	}
	return 3
}

func firstOverlap(path string, protected []string) string {
	for _, p := range protected {
		if p == "" {
			continue
		}
		if overlaps(path, p) {
			return p
		}
	}
	return ""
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
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func copyBrowsers(in []BrowserTarget) []BrowserTarget {
	if len(in) == 0 {
		return nil
	}
	out := make([]BrowserTarget, len(in))
	for i, b := range in {
		b.Profiles = append([]string(nil), b.Profiles...)
		out[i] = b
	}
	return out
}
