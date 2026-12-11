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

func (l Level) MarshalText() ([]byte, error) {
	return []byte(l.String()), nil
}

func (l *Level) UnmarshalText(text []byte) error {
	parsed, err := ParseLevel(string(text))
	if err != nil {
		return err
	}
	*l = parsed
	return nil
}

type RootSource int

const (
	RootDefault RootSource = iota + 1
	RootEnvironment
	RootFlag
)

func ParseRootSource(s string) (RootSource, error) {
	switch s {
	case "default":
		return RootDefault, nil
	case "environment":
		return RootEnvironment, nil
	case "flag":
		return RootFlag, nil
	}
	return 0, fmt.Errorf("%w: %q", ErrInvalidRootSource, s)
}

func (r RootSource) String() string {
	switch r {
	case RootDefault:
		return "default"
	case RootEnvironment:
		return "environment"
	case RootFlag:
		return "flag"
	}
	return fmt.Sprintf("RootSource(%d)", int(r))
}

func (r RootSource) MarshalText() ([]byte, error) {
	return []byte(r.String()), nil
}

func (r *RootSource) UnmarshalText(text []byte) error {
	parsed, err := ParseRootSource(string(text))
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}

type Kind int

const (
	KindDir Kind = iota + 1
	KindFile
	KindFileGlob
	KindJSONField
	KindJSONSubfield
	KindJSONKeep
	KindCredential
	KindCredentialFile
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
	case "json-subfield":
		return KindJSONSubfield, nil
	case "json-keep":
		return KindJSONKeep, nil
	case "credential":
		return KindCredential, nil
	case "credential-file":
		return KindCredentialFile, nil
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
	case KindJSONSubfield:
		return "json-subfield"
	case KindJSONKeep:
		return "json-keep"
	case KindCredential:
		return "credential"
	case KindCredentialFile:
		return "credential-file"
	case KindBrowserProfile:
		return "browser-profile"
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

func (k Kind) MarshalText() ([]byte, error) {
	return []byte(k.String()), nil
}

func (k *Kind) UnmarshalText(text []byte) error {
	parsed, err := ParseKind(string(text))
	if err != nil {
		return err
	}
	*k = parsed
	return nil
}

func (k Kind) Removable() bool {
	switch k {
	case KindDir, KindFile, KindFileGlob, KindJSONField, KindJSONSubfield, KindCredential, KindCredentialFile:
		return true
	case KindJSONKeep, KindBrowserProfile:
		return false
	}
	return false
}

type Action int

const (
	ActionMove Action = iota + 1
	ActionRemoveJSONField
	ActionPruneJSONObject
	ActionDeleteCredential
)

func ParseAction(s string) (Action, error) {
	switch s {
	case "move":
		return ActionMove, nil
	case "remove-json-field":
		return ActionRemoveJSONField, nil
	case "prune-json-object":
		return ActionPruneJSONObject, nil
	case "delete-credential":
		return ActionDeleteCredential, nil
	}
	return 0, fmt.Errorf("%w: %q", ErrInvalidAction, s)
}

func (a Action) String() string {
	switch a {
	case ActionMove:
		return "move"
	case ActionRemoveJSONField:
		return "remove-json-field"
	case ActionPruneJSONObject:
		return "prune-json-object"
	case ActionDeleteCredential:
		return "delete-credential"
	}
	return fmt.Sprintf("Action(%d)", int(a))
}

func (a Action) MarshalText() ([]byte, error) {
	return []byte(a.String()), nil
}

func (a *Action) UnmarshalText(text []byte) error {
	parsed, err := ParseAction(string(text))
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

func (a Action) Reversible() bool {
	switch a {
	case ActionMove, ActionRemoveJSONField, ActionPruneJSONObject:
		return true
	case ActionDeleteCredential:
		return false
	}
	return false
}

var (
	ErrInvalidLevel          = errors.New("claudeclean: invalid level")
	ErrInvalidKind           = errors.New("claudeclean: invalid kind")
	ErrInvalidRootSource     = errors.New("claudeclean: invalid config root source")
	ErrInvalidAction         = errors.New("claudeclean: invalid action")
	ErrInvalidEntry          = errors.New("claudeclean: invalid inventory entry")
	ErrProtectedOverlap      = errors.New("claudeclean: path overlaps a protected path")
	ErrBrowserIsGuidedOnly   = errors.New("claudeclean: browser data is never deleted by the program")
	ErrCredentialOutsideHigh = errors.New("claudeclean: credentials belong to the high layer")
	ErrDuplicateEntry        = errors.New("claudeclean: duplicate inventory entry")
)
