package claudeclean

import (
	"errors"
	"fmt"
)

type Level int

const (
	LevelAll Level = iota
	LevelLow
	LevelMedium
	LevelHigh
)

func ParseLevel(s string) (Level, error) {
	switch s {
	case "", "all":
		return LevelAll, nil
	case "low":
		return LevelLow, nil
	case "medium":
		return LevelMedium, nil
	case "high":
		return LevelHigh, nil
	}
	return LevelAll, fmt.Errorf("%w: %q", ErrInvalidLevel, s)
}

func (l Level) String() string {
	switch l {
	case LevelAll:
		return "all"
	case LevelLow:
		return "low"
	case LevelMedium:
		return "medium"
	case LevelHigh:
		return "high"
	}
	return fmt.Sprintf("Level(%d)", int(l))
}

type Kind int

const (
	KindDir Kind = iota + 1
	KindFile
	KindFileGlob
	KindJSONField
	KindCredential
	KindBrowserProfile
)

func ParseKind(s string) (Kind, error) {
	switch s {
	case "dir":
		return KindDir, nil
	case "file":
		return KindFile, nil
	case "file-glob":
		return KindFileGlob, nil
	case "json-field":
		return KindJSONField, nil
	case "credential":
		return KindCredential, nil
	case "browser-profile":
		return KindBrowserProfile, nil
	}
	return 0, fmt.Errorf("%w: %q", ErrInvalidKind, s)
}

func (k Kind) String() string {
	switch k {
	case KindDir:
		return "dir"
	case KindFile:
		return "file"
	case KindFileGlob:
		return "file-glob"
	case KindJSONField:
		return "json-field"
	case KindCredential:
		return "credential"
	case KindBrowserProfile:
		return "browser-profile"
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

func (k Kind) Removable() bool {
	switch k {
	case KindDir, KindFile, KindFileGlob, KindJSONField, KindCredential:
		return true
	case KindBrowserProfile:
		return false
	}
	return false
}

type Action int

const (
	ActionMove Action = iota + 1
	ActionRemoveJSONField
	ActionDeleteCredential
)

func (a Action) String() string {
	switch a {
	case ActionMove:
		return "move"
	case ActionRemoveJSONField:
		return "remove-json-field"
	case ActionDeleteCredential:
		return "delete-credential"
	}
	return fmt.Sprintf("Action(%d)", int(a))
}

func (a Action) Reversible() bool {
	switch a {
	case ActionMove, ActionRemoveJSONField:
		return true
	case ActionDeleteCredential:
		return false
	}
	return false
}

var (
	ErrInvalidLevel          = errors.New("claudeclean: invalid level")
	ErrInvalidKind           = errors.New("claudeclean: invalid kind")
	ErrInvalidEntry          = errors.New("claudeclean: invalid inventory entry")
	ErrProtectedOverlap      = errors.New("claudeclean: path overlaps a protected path")
	ErrBrowserIsGuidedOnly   = errors.New("claudeclean: browser data is never deleted by the program")
	ErrCredentialOutsideHigh = errors.New("claudeclean: credentials belong to the high layer")
	ErrDuplicateEntry        = errors.New("claudeclean: duplicate inventory entry")
)
