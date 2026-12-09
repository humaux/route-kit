package port

import "github.com/humaux/route-kit/internal/domain/routing"

type LockEntry struct {
	ID     string
	Repo   string
	Commit string
	Path   string
	SHA256 string
}

type Lock struct {
	SchemaVersion int
	Sources       []LockEntry
}

type Source interface {
	Fetch(entry LockEntry) ([]byte, error)
}

type Sink interface {
	Write(name string, data []byte) error
}

type EmitOutput struct {
	Name string
	Data []byte
}

type Emitter interface {
	Emit(setID string, rules []routing.Rule) []EmitOutput
}

type LockReader interface {
	ReadLock(path string) (Lock, error)
}

type AIReader interface {
	ReadAI(path string) ([]routing.Rule, error)
}

type WebRTCReader interface {
	ReadWebRTC(path string) ([]routing.Rule, error)
}

type SamplesReader interface {
	ReadSamples(path string) ([]routing.Sample, error)
}

type ManifestWriter interface {
	WriteManifest(outDir string, lockPath string, files map[string][]byte) error
}
