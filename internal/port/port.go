package port

import (
	"context"
	"errors"

	"github.com/humaux/route-kit/internal/domain/claudeclean"
	"github.com/humaux/route-kit/internal/domain/posture"
	"github.com/humaux/route-kit/internal/domain/routing"
)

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

type BundleEmitter interface {
	EmitBundle(rulesBySet map[string][]routing.Rule) ([]EmitOutput, error)
}

type LockReader interface {
	ReadLock(path string) (Lock, error)
}

type AIReader interface {
	ReadAI(path string) ([]routing.Rule, error)
}

type AIBlockReader interface {
	ReadAIBlock(path string) ([]routing.Rule, error)
}

type AIIPReader interface {
	ReadAIIP(path string) ([]routing.Rule, error)
}

type WebRTCReader interface {
	ReadWebRTC(path string) ([]routing.Rule, error)
}

type RejectExtraReader interface {
	ReadRejectExtra(path string) ([]routing.Rule, error)
}

type SamplesReader interface {
	ReadSamples(path string) ([]routing.Sample, error)
}

type ManifestWriter interface {
	WriteManifest(outDir string, lockPath string, files map[string][]byte) error
}

type EgressObservation struct {
	Source   string
	IP       string
	Prefix   string
	ASN      string
	Country  string
	Timezone string
}

type GeoIPClient interface {
	Lookup(ctx context.Context) ([]EgressObservation, error)
}

type MihomoStatus struct {
	Reachable         bool
	Version           string
	Mode              string
	ProxyCount        int
	RuleCount         int
	AIBlockPresent    bool
	AIBlockBeforeAI   bool
	TUNEnabled        *bool `json:"tun_enabled"`
	WebRTCGuardListed *bool `json:"webrtc_guard_listed"`
}

type MihomoClient interface {
	Inspect(ctx context.Context) (MihomoStatus, error)
}

type SystemState struct {
	Timezone         string `json:"timezone"`
	AutoTimezone     bool   `json:"auto_timezone"`
	LocationServices bool   `json:"location_services"`
	LocationKnown    bool   `json:"location_known"`
}

type SystemAdapter interface {
	Observe(ctx context.Context) (SystemState, error)
	ApplyStep(ctx context.Context, step posture.Step) error
	Restore(ctx context.Context, state SystemState) error
}

type PostureProgress interface {
	Confirm(plan posture.Plan) error
	ReportStep(step posture.Step, outcome error) error
}

type BackupStore interface {
	// SaveBackup must fail with fs.ErrExist on collision unless force is set.
	SaveBackup(path string, state SystemState, force bool) error
	// LoadBackup requires all four fields, including explicit false values.
	LoadBackup(path string) (SystemState, error)
}

type DNSCheck struct {
	Host      string   `json:"host"`
	Addresses []string `json:"addresses,omitempty"`
	FakeIP    bool     `json:"fake_ip"`
	Error     string   `json:"error,omitempty"`
}

type IPv6Check struct {
	Reachable bool   `json:"reachable"`
	IP        string `json:"ip,omitempty"`
	Prefix    string `json:"prefix,omitempty"`
	Error     string `json:"error,omitempty"`
}

type NetProbe interface {
	CheckDNS(ctx context.Context, host string) DNSCheck
	CheckIPv6(ctx context.Context) IPv6Check
}

type StunCandidate struct {
	Endpoint string `json:"endpoint"`
	IP       string `json:"ip,omitempty"`
	Prefix   string `json:"prefix,omitempty"`
	Error    string `json:"error,omitempty"`
}

type StunProbe interface {
	Probe(ctx context.Context, endpoints []string) []StunCandidate
}

type LocationStatus struct {
	Known   bool   `json:"known"`
	Enabled bool   `json:"enabled"`
	Note    string `json:"note,omitempty"`
}

type LocationReader interface {
	ReadLocation(ctx context.Context) LocationStatus
}

var (
	ErrProcessCheckUnavailable = errors.New("claudeclean: neither ps nor lsof can list processes")
)

type ClaudeInventory interface {
	Scan(ctx context.Context) (claudeclean.Inventory, error)
}

type ClaudeRemover interface {
	Delete(ctx context.Context, step claudeclean.Step) error
}

type ClaudeJSONEditor interface {
	RemoveFields(path string, fields []string) error
	PruneObject(path, field string, keep []string) error
}

type CredentialStore interface {
	Exists(ctx context.Context, service string) (bool, error)
	Delete(ctx context.Context, service string) error
}

type ClaudeCredentialFileStore interface {
	Delete(path string) error
}

type ProcessCheck struct {
	Method  string
	Running []string
}

type ProcessChecker interface {
	Check(ctx context.Context) (ProcessCheck, error)
}

type ClaudeConfigDirSetter interface {
	SetClaudeConfigDir(dir string)
}
