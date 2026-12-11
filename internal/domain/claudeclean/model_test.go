package claudeclean

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestParseLevel(t *testing.T) {
	tests := []struct {
		in      string
		want    Level
		wantErr bool
	}{
		{in: "", want: LevelAll},
		{in: "all", want: LevelAll},
		{in: "low", want: LevelLow},
		{in: "medium", want: LevelMedium},
		{in: "high", want: LevelHigh},
		{in: "HIGH", wantErr: true},
		{in: "everything", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseLevel(tt.in)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidLevel) {
					t.Fatalf("err = %v, want %v", err, ErrInvalidLevel)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got != tt.want {
				t.Fatalf("level = %s, want %s", got, tt.want)
			}
			if parsed, err := ParseLevel(got.String()); err != nil || parsed != tt.want {
				t.Fatalf("round trip of %q failed: %s, %v", got.String(), parsed, err)
			}
		})
	}
}

func TestLevelNames(t *testing.T) {
	for lvl, want := range map[Level]string{
		LevelAll:    "all",
		LevelLow:    "low",
		LevelMedium: "medium",
		LevelHigh:   "high",
	} {
		if lvl.String() != want {
			t.Fatalf("%d = %q, want %q", int(lvl), lvl.String(), want)
		}
	}
	if got := Level(99).String(); got != "Level(99)" {
		t.Fatalf("unknown level = %q", got)
	}
}

func TestParseKind(t *testing.T) {
	for in, want := range map[string]Kind{
		"dir":             KindDir,
		"file":            KindFile,
		"file-glob":       KindFileGlob,
		"json-field":      KindJSONField,
		"credential":      KindCredential,
		"credential-file": KindCredentialFile,
		"browser-profile": KindBrowserProfile,
	} {
		got, err := ParseKind(in)
		if err != nil {
			t.Fatalf("%q: unexpected err: %v", in, err)
		}
		if got != want {
			t.Fatalf("%q = %s, want %s", in, got, want)
		}
		if got.String() != in {
			t.Fatalf("round trip of %q gave %q", in, got.String())
		}
	}
	if _, err := ParseKind("symlink"); !errors.Is(err, ErrInvalidKind) {
		t.Fatalf("err = %v, want %v", err, ErrInvalidKind)
	}
}

func TestKindNames(t *testing.T) {
	for kind, want := range map[Kind]string{
		KindDir:            "dir",
		KindFile:           "file",
		KindFileGlob:       "file-glob",
		KindJSONField:      "json-field",
		KindCredential:     "credential",
		KindCredentialFile: "credential-file",
		KindBrowserProfile: "browser-profile",
	} {
		if kind.String() != want {
			t.Fatalf("%d = %q, want %q", int(kind), kind.String(), want)
		}
	}
	if got := Kind(99).String(); got != "Kind(99)" {
		t.Fatalf("unknown kind = %q", got)
	}
}

func TestKindRemovable(t *testing.T) {
	for kind, want := range map[Kind]bool{
		KindDir:            true,
		KindFile:           true,
		KindFileGlob:       true,
		KindJSONField:      true,
		KindCredential:     true,
		KindCredentialFile: true,
		KindBrowserProfile: false,
	} {
		if kind.Removable() != want {
			t.Fatalf("%s.Removable() = %v, want %v", kind, kind.Removable(), want)
		}
	}
	if Kind(99).Removable() {
		t.Fatalf("an unknown kind must never be treated as removable")
	}
}

func TestActionNames(t *testing.T) {
	for action, want := range map[Action]string{
		ActionMove:             "move",
		ActionRemoveJSONField:  "remove-json-field",
		ActionDeleteCredential: "delete-credential",
	} {
		if action.String() != want {
			t.Fatalf("%d = %q, want %q", int(action), action.String(), want)
		}
	}
	if got := Action(99).String(); got != "Action(99)" {
		t.Fatalf("unknown action = %q", got)
	}
}

func TestActionReversible(t *testing.T) {
	for action, want := range map[Action]bool{
		ActionMove:             true,
		ActionRemoveJSONField:  true,
		ActionDeleteCredential: false,
	} {
		if action.Reversible() != want {
			t.Fatalf("%s.Reversible() = %v, want %v", action, action.Reversible(), want)
		}
	}
	if Action(99).Reversible() {
		t.Fatalf("an unknown action must never be treated as reversible")
	}
}

func TestEnumsMarshalAsStrings(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  string
	}{
		{name: "level all", value: LevelAll, want: `"all"`},
		{name: "level medium", value: LevelMedium, want: `"medium"`},
		{name: "kind file glob", value: KindFileGlob, want: `"file-glob"`},
		{name: "action remove field", value: ActionRemoveJSONField, want: `"remove-json-field"`},
		{name: "action delete credential", value: ActionDeleteCredential, want: `"delete-credential"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.value)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if string(got) != tt.want {
				t.Fatalf("marshal = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestEnumsRoundTripThroughText(t *testing.T) {
	var level Level
	if err := level.UnmarshalText([]byte("high")); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if level != LevelHigh {
		t.Fatalf("level = %v, want high", level)
	}
	var action Action
	if err := action.UnmarshalText([]byte("delete-credential")); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if action != ActionDeleteCredential {
		t.Fatalf("action = %v, want delete-credential", action)
	}
	var kind Kind
	if err := kind.UnmarshalText([]byte("file-glob")); err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if kind != KindFileGlob {
		t.Fatalf("kind = %v, want file-glob", kind)
	}
	if err := kind.UnmarshalText([]byte("nope")); !errors.Is(err, ErrInvalidKind) {
		t.Fatalf("err = %v, want ErrInvalidKind", err)
	}
	if err := action.UnmarshalText([]byte("nope")); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("err = %v, want ErrInvalidAction", err)
	}
}

func TestEmptyPlanMarshalsEmptyArrays(t *testing.T) {
	plan, err := NewPlan(Inventory{}, LevelLow)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	text := string(raw)
	for _, want := range []string{`"level":"low"`, `"steps":[]`, `"guided":[]`, `"browsers":[]`, `"unrecognized":[]`} {
		if !strings.Contains(text, want) {
			t.Fatalf("json %s does not contain %s", text, want)
		}
	}
	if strings.Contains(text, "null") {
		t.Fatalf("json %s must not contain null", text)
	}
}

func TestStepMarshalsSnakeCaseWithTextField(t *testing.T) {
	plan, err := NewPlan(Inventory{Entries: []Entry{
		{Path: "~/.claude.json", Resolved: "/h/.claude.json", Level: LevelHigh, Kind: KindJSONField, Field: "machineID"},
	}}, LevelHigh)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	raw, err := json.Marshal(plan.Steps[0])
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	text := string(raw)
	for _, want := range []string{`"action":"remove-json-field"`, `"kind":"json-field"`, `"level":"high"`, `"field":"machineID"`, `"cowork_bytes":0`} {
		if !strings.Contains(text, want) {
			t.Fatalf("json %s does not contain %s", text, want)
		}
	}
}

func TestParseRootSource(t *testing.T) {
	tests := []struct {
		in      string
		want    RootSource
		wantErr bool
	}{
		{in: "default", want: RootDefault},
		{in: "environment", want: RootEnvironment},
		{in: "flag", want: RootFlag},
		{in: "", wantErr: true},
		{in: "env", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseRootSource(tt.in)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidRootSource) {
					t.Fatalf("err = %v, want ErrInvalidRootSource", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if got != tt.want {
				t.Fatalf("ParseRootSource(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestRootSourceRoundTrip(t *testing.T) {
	for source, want := range map[RootSource]string{
		RootDefault:     "default",
		RootEnvironment: "environment",
		RootFlag:        "flag",
	} {
		if source.String() != want {
			t.Fatalf("%d = %q, want %q", int(source), source.String(), want)
		}
		text, err := source.MarshalText()
		if err != nil {
			t.Fatalf("marshal %d: %v", int(source), err)
		}
		var back RootSource
		if err := back.UnmarshalText(text); err != nil {
			t.Fatalf("unmarshal %q: %v", text, err)
		}
		if back != source {
			t.Fatalf("round trip %q = %v, want %v", text, back, source)
		}
	}
	if got := RootSource(99).String(); got != "RootSource(99)" {
		t.Fatalf("unknown source = %q", got)
	}
}
