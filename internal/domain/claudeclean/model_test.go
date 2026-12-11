package claudeclean

import (
	"errors"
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
