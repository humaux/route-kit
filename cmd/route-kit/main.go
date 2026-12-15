package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/humaux/route-kit/internal/adapter/emit/mihomo"
	"github.com/humaux/route-kit/internal/adapter/emit/multi"
	"github.com/humaux/route-kit/internal/adapter/emit/singbox"
	"github.com/humaux/route-kit/internal/adapter/emit/surge"
	"github.com/humaux/route-kit/internal/adapter/emit/v2dat"
	"github.com/humaux/route-kit/internal/adapter/fs"
	"github.com/humaux/route-kit/internal/adapter/geoip"
	"github.com/humaux/route-kit/internal/adapter/mihomoapi"
	"github.com/humaux/route-kit/internal/adapter/netprobe"
	"github.com/humaux/route-kit/internal/adapter/stun"
	"github.com/humaux/route-kit/internal/adapter/system"
	"github.com/humaux/route-kit/internal/adapter/upstream"
	"github.com/humaux/route-kit/internal/app"
	"github.com/humaux/route-kit/internal/port"
)

var version = "dev"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "version", "--version":
		fmt.Println("route-kit", version)
	case "build":
		runBuild(os.Args[2:])
	case "verify":
		runVerify(os.Args[2:])
	case "doctor":
		runDoctor(os.Args[2:])
	case "posture":
		runPosture(os.Args[2:])
	case "claude-clean":
		runClaudeClean(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "route-kit: unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: route-kit <version|build|verify|doctor|posture|claude-clean>")
	fmt.Fprintln(os.Stderr, "  build   --lock <file> --ai <file> [--ai-block <file>] [--ai-ip <file>] --webrtc <file> [--reject-extra <file>] --out <dir>")
	fmt.Fprintln(os.Stderr, "  verify  --lock <file> --ai <file> [--ai-block <file>] [--ai-ip <file>] --webrtc <file> [--reject-extra <file>] --samples <file>")
	fmt.Fprintln(os.Stderr, "  doctor  [--mihomo <url>] [--secret <token>] [--proxy <url>] [--dns-host <host>] [--stun <hosts>] [--lock <file> --ai <file> [--ai-block <file>] [--ai-ip <file>] --webrtc <file> --samples <file> [--reject-extra <file>]] [--raw] [--json]")
	fmt.Fprintln(os.Stderr, "  posture <plan|apply|restore> [flags]")
	fmt.Fprintln(os.Stderr, "  claude-clean <plan|apply> [--level low|medium|high|all] [--data <dir>] [--apply] [--yes] [--old-backups <dir>] [--json] [--verbose]")
}

func confirmChanges(in io.Reader, out io.Writer, preview string) error {
	if _, err := io.WriteString(out, preview+"type CONFIRM to continue: "); err != nil {
		return errors.New("could not display the confirmation prompt")
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil {
		return errors.New("could not read a complete confirmation line")
	}
	if strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r") != "CONFIRM" {
		return errors.New("input did not match CONFIRM")
	}
	return nil
}

func mustParse(fs2 *flag.FlagSet, args []string) {
	if err := fs2.Parse(args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

func runBuild(args []string) {
	fs2 := flag.NewFlagSet("build", flag.ExitOnError)
	lock := fs2.String("lock", "", "path to upstream.lock")
	ai := fs2.String("ai", "", "path to ai.json")
	aiBlock := fs2.String("ai-block", "", "optional path to ai-block.json")
	aiIP := fs2.String("ai-ip", "", "optional path to ai-ip.json")
	webrtc := fs2.String("webrtc", "", "path to webrtc-guard.json")
	rejectExtra := fs2.String("reject-extra", "", "optional path to reject-extra.json")
	out := fs2.String("out", "", "output directory")
	mustParse(fs2, args)
	if *lock == "" || *ai == "" || *webrtc == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "build: --lock, --ai, --webrtc and --out are required")
		os.Exit(2)
	}
	a := fs.New()
	cfg := app.BuildConfig{LockPath: *lock, AIPath: *ai, AIBlockPath: *aiBlock, AIIPPath: *aiIP, WebRTCPath: *webrtc, RejectExtraPath: *rejectExtra, OutDir: *out}
	ports := app.BuildPorts{
		Lock:        a,
		AI:          a,
		AIBlock:     a,
		AIIP:        a,
		WebRTC:      a,
		RejectExtra: a,
		Source:      upstream.New(),
		Emitter: multi.New(
			mihomo.NewEmitter(),
			surge.NewEmitter(),
			singbox.NewEmitter(),
		),
		Bundle:   v2dat.NewBundle(),
		Sink:     a,
		Manifest: a,
	}
	if err := app.Build(cfg, ports); err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.Exit(1)
	}
}

func runVerify(args []string) {
	fs2 := flag.NewFlagSet("verify", flag.ExitOnError)
	lock := fs2.String("lock", "", "path to upstream.lock")
	ai := fs2.String("ai", "", "path to ai.json")
	aiBlock := fs2.String("ai-block", "", "optional path to ai-block.json")
	aiIP := fs2.String("ai-ip", "", "optional path to ai-ip.json")
	webrtc := fs2.String("webrtc", "", "path to webrtc-guard.json")
	rejectExtra := fs2.String("reject-extra", "", "optional path to reject-extra.json")
	samples := fs2.String("samples", "", "path to first-match.json")
	mustParse(fs2, args)
	if *lock == "" || *ai == "" || *webrtc == "" || *samples == "" {
		fmt.Fprintln(os.Stderr, "verify: --lock, --ai, --webrtc and --samples are required")
		os.Exit(2)
	}
	a := fs.New()
	cfg := app.VerifyConfig{LockPath: *lock, AIPath: *ai, AIBlockPath: *aiBlock, AIIPPath: *aiIP, WebRTCPath: *webrtc, RejectExtraPath: *rejectExtra, SamplesPath: *samples}
	ports := verifyPorts(a)
	mismatches, err := app.Verify(cfg, ports)
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify:", err)
		os.Exit(1)
	}
	if len(mismatches) == 0 {
		fmt.Println("verify: all samples pass")
		if list, rerr := a.ReadSamples(*samples); rerr == nil {
			for _, s := range list {
				if s.Note != "" {
					fmt.Printf("NOTE host=%s ip=%s note=%q\n", s.Host, s.IP, s.Note)
				}
			}
		}
		return
	}
	for _, m := range mismatches {
		if m.Sample.Note != "" {
			fmt.Printf("FAIL host=%s ip=%s port=%d want action=%s set=%q got action=%s set=%q note=%q\n",
				m.Sample.Host,
				m.Sample.IP,
				m.Sample.Port,
				m.Sample.Action, m.Sample.Set,
				m.Got.Action, m.Got.Set,
				m.Sample.Note)
			continue
		}
		fmt.Printf("FAIL host=%s ip=%s port=%d want action=%s set=%q got action=%s set=%q\n",
			m.Sample.Host,
			m.Sample.IP,
			m.Sample.Port,
			m.Sample.Action, m.Sample.Set,
			m.Got.Action, m.Got.Set)
	}
	os.Exit(1)
}

func verifyPorts(a *fs.Adapter) app.VerifyPorts {
	return app.VerifyPorts{
		Lock:        a,
		AI:          a,
		AIBlock:     a,
		AIIP:        a,
		WebRTC:      a,
		RejectExtra: a,
		Source:      upstream.New(),
		Samples:     a,
	}
}

func doctorConfigFlags(flags *flag.FlagSet, cfg *app.DoctorConfig) *string {
	var proxyURL string
	flags.Func("proxy", "HTTP/SOCKS5 proxy `URL` for GeoIP and IPv6 lookups", func(value string) error {
		proxyURL = value
		cfg.ProxyConfigured = value != ""
		return nil
	})
	flags.StringVar(&cfg.DNSHost, "dns-host", "", "system DNS lookup for `host` outside --proxy (default without proxy: api.anthropic.com)")
	flags.Func("stun", "direct UDP to comma-separated `endpoints` outside --proxy (default without proxy: "+strings.Join(stun.DefaultEndpoints, ",")+")", func(value string) error {
		cfg.StunEndpoints = []string{}
		for _, s := range strings.Split(value, ",") {
			if endpoint := strings.TrimSpace(s); endpoint != "" {
				cfg.StunEndpoints = append(cfg.StunEndpoints, endpoint)
			}
		}
		return nil
	})
	var inputs app.VerifyConfig
	bind := func(name string, path *string, help string) {
		flags.Func(name, help, func(value string) error {
			cfg.Verify = &inputs
			*path = value
			return nil
		})
	}
	bind("lock", &inputs.LockPath, "path to upstream.lock for the first-match check")
	bind("ai", &inputs.AIPath, "path to ai.json for the first-match check")
	bind("ai-block", &inputs.AIBlockPath, "optional path to ai-block.json")
	bind("ai-ip", &inputs.AIIPPath, "optional path to ai-ip.json")
	bind("webrtc", &inputs.WebRTCPath, "path to webrtc-guard.json for the first-match check")
	bind("reject-extra", &inputs.RejectExtraPath, "optional path to reject-extra.json")
	bind("samples", &inputs.SamplesPath, "path to first-match.json for the first-match check")
	return &proxyURL
}

func doctorClients(proxyURL string) (*geoip.Client, *netprobe.Client, error) {
	geo, err := geoip.New(proxyURL)
	if err != nil {
		return nil, nil, err
	}
	probe, err := netprobe.New(proxyURL)
	return geo, probe, err
}

func runDoctor(args []string) {
	fs2 := flag.NewFlagSet("doctor", flag.ExitOnError)
	mihomoURL := fs2.String("mihomo", mihomoapi.DefaultBaseURL, "mihomo controller URL")
	secret := fs2.String("secret", "", "mihomo controller bearer secret")
	var docCfg app.DoctorConfig
	proxyURL := doctorConfigFlags(fs2, &docCfg)
	raw := fs2.Bool("raw", false, "include unredacted egress IPs in local output")
	asJSON := fs2.Bool("json", false, "output report as JSON")
	mustParse(fs2, args)

	geoClient, probe, err := doctorClients(*proxyURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "doctor:", err)
		os.Exit(2)
	}
	a := fs.New()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	docCfg.Raw = *raw
	docCfg.SystemZone = localTimezone(ctx)
	docPorts := app.DoctorPorts{
		GeoIP:    geoClient,
		Mihomo:   mihomoapi.New(*mihomoURL, *secret),
		NetProbe: probe,
		Stun:     stun.New(),
		Location: system.NewLocationReader(),
	}
	if docCfg.Verify != nil {
		docPorts.Verify = verifyPorts(a)
	}
	rep, err := app.Doctor(ctx, docCfg, docPorts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "doctor:", err)
		os.Exit(1)
	}
	if err := writeDoctorReport(os.Stdout, rep, *raw, *asJSON); err != nil {
		fmt.Fprintln(os.Stderr, "doctor:", err)
		os.Exit(1)
	}
	if rep.FirstMatchError != "" || (rep.FirstMatchChecked && !rep.FirstMatchPass) {
		os.Exit(1)
	}
}

func writeDoctorReport(w io.Writer, rep app.DoctorReport, raw, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	var text bytes.Buffer
	fmt.Fprintf(&text, "system_timezone: %s\n", rep.SystemTimezone)
	if rep.TimezoneConflict != "" {
		fmt.Fprintf(&text, "egress_timezone: conflict (%s)\n", rep.TimezoneConflict)
	} else {
		fmt.Fprintf(&text, "egress_timezone: %s (aligned=%v)\n", rep.EgressTimezone, rep.TimezoneAligned)
	}
	for _, o := range rep.Egress {
		if raw && o.IP != "" {
			fmt.Fprintf(&text, "egress[%s]: ip=%s prefix=%s asn=%s country=%s tz=%s\n", o.Source, o.IP, o.Prefix, o.ASN, o.Country, o.Timezone)
		} else {
			fmt.Fprintf(&text, "egress[%s]: prefix=%s asn=%s country=%s tz=%s\n", o.Source, o.Prefix, o.ASN, o.Country, o.Timezone)
		}
	}
	if rep.DNSSkipped {
		fmt.Fprintln(&text, "dns: skipped")
	} else if rep.DNS != nil {
		fmt.Fprintf(&text, "dns[%s]: fake_ip=%v err=%q\n", rep.DNS.Host, rep.DNS.FakeIP, rep.DNS.Error)
	}
	if rep.IPv6 != nil {
		if rep.IPv6.Reachable {
			fmt.Fprintf(&text, "ipv6: reachable prefix=%s\n", rep.IPv6.Prefix)
		} else {
			fmt.Fprintln(&text, "ipv6: unreachable")
		}
	}
	if rtc := rep.WebRTC; rtc != nil {
		fmt.Fprintf(&text, "webrtc: status=%s\n", rtc.Status)
		fmt.Fprintf(&text, "  scope=%s (browser ICE candidates not observable)\n", rtc.Scope)
		if rtc.ProxyGuidance != "" {
			fmt.Fprintln(&text, "  proxy_guidance:", rtc.ProxyGuidance)
		}
		fmt.Fprintf(&text, "  special_use=%d same_family_match=%d same_family_mismatch=%d no_same_family_egress=%d probe_failed=%d\n",
			rtc.SpecialUse, rtc.SameFamilyMatch, rtc.SameFamilyMismatch, rtc.NoSameFamilyEgress, rtc.ProbeFailed)
		for _, c := range rtc.Candidates {
			if c.Error != "" {
				fmt.Fprintf(&text, "  stun[%s]: err=%q\n", c.Endpoint, c.Error)
			} else if raw && c.IP != "" {
				fmt.Fprintf(&text, "  stun[%s]: ip=%s prefix=%s\n", c.Endpoint, c.IP, c.Prefix)
			} else {
				fmt.Fprintf(&text, "  stun[%s]: prefix=%s\n", c.Endpoint, c.Prefix)
			}
		}
	}
	if rep.Location != nil {
		fmt.Fprintf(&text, "location: known=%v enabled=%v note=%q\n", rep.Location.Known, rep.Location.Enabled, rep.Location.Note)
	}
	if rep.FirstMatchError != "" {
		fmt.Fprintf(&text, "first_match: error=%q\n", rep.FirstMatchError)
	} else if rep.FirstMatchChecked {
		fmt.Fprintf(&text, "first_match: pass=%v fails=%d\n", rep.FirstMatchPass, rep.FirstMatchFails)
	}
	if rep.Mihomo.Reachable {
		fmt.Fprintf(&text, "mihomo: reachable version=%s mode=%s proxies=%d rules=%d\n", rep.Mihomo.Version, rep.Mihomo.Mode, rep.Mihomo.ProxyCount, rep.Mihomo.RuleCount)
		fmt.Fprintf(&text, "ai_block: present=%v before_ai=%v\n", rep.Mihomo.AIBlockPresent, rep.Mihomo.AIBlockBeforeAI)
	} else {
		fmt.Fprintln(&text, "mihomo: unreachable")
		fmt.Fprintln(&text, "ai_block: unknown")
	}
	label := func(value *bool, yes, no string) string {
		if value == nil {
			return "unknown"
		}
		if *value {
			return yes
		}
		return no
	}
	fmt.Fprintf(&text, "mihomo_webrtc: tun=%s guard_listed=%s browser_udp=unverified\n",
		label(rep.Mihomo.TUNEnabled, "on", "off"), label(rep.Mihomo.WebRTCGuardListed, "yes", "no"))
	_, err := text.WriteTo(w)
	return err
}

func localTimezone(ctx context.Context) string {
	return resolveLocalTimezone(ctx, system.New().Observe)
}

func resolveLocalTimezone(ctx context.Context, observe func(context.Context) (port.SystemState, error)) string {
	if observe != nil {
		if state, err := observe(ctx); err == nil && state.Timezone != "" {
			return state.Timezone
		}
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		const marker = "zoneinfo/"
		if idx := strings.Index(target, marker); idx >= 0 {
			return target[idx+len(marker):]
		}
	}
	return time.Now().Location().String()
}

func runPosture(args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: route-kit posture <plan|apply|restore> [flags]")
		os.Exit(2)
	}
	switch args[0] {
	case "plan":
		runPosturePlan(args[1:])
	case "apply":
		runPostureApply(args[1:])
	case "restore":
		runPostureRestore(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "posture: unknown subcommand %q\n", args[0])
		os.Exit(2)
	}
}

func runPosturePlan(args []string) {
	fs2 := flag.NewFlagSet("posture plan", flag.ExitOnError)
	proxyURL := fs2.String("proxy", "", "HTTP/SOCKS5 proxy URL for GeoIP lookups")
	asJSON := fs2.Bool("json", false, "output plan as JSON")
	mustParse(fs2, args)

	geoClient, err := geoip.New(*proxyURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "posture plan:", err)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	plan, _, err := app.PosturePlan(ctx, app.PosturePorts{
		GeoIP:  geoClient,
		System: system.New(),
		Backup: fs.New(),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "posture plan:", err)
		os.Exit(1)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(plan)
		return
	}
	if plan.Empty() {
		fmt.Printf("posture: already aligned with %s (no changes)\n", plan.Target)
		return
	}
	fmt.Printf("target_timezone: %s\n", plan.Target)
	for _, s := range plan.Steps {
		fmt.Printf("step: %s (%s -> %s)\n", s.Kind, s.From, s.To)
	}
}

func runPostureApply(args []string) {
	fs2 := flag.NewFlagSet("posture apply", flag.ExitOnError)
	proxyURL := fs2.String("proxy", "", "HTTP/SOCKS5 proxy URL for GeoIP lookups")
	backupPath := fs2.String("backup", "", "path to save pre-change backup (default: <user config dir>/route-kit/posture-backup.json)")
	doApply := fs2.Bool("apply", false, "execute the plan (without --apply only prints the plan)")
	force := fs2.Bool("force", false, "overwrite an existing backup file")
	yes := fs2.Bool("yes", false, "confirm system changes with --apply when stdin is not a terminal")
	mustParse(fs2, args)
	if fs2.NArg() != 0 || (*yes && !*doApply) {
		fmt.Fprintln(os.Stderr, "posture apply: expected flags only, --yes requires --apply")
		os.Exit(2)
	}
	resolvedBackup, err := resolveBackupPath(*backupPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "posture apply:", err)
		os.Exit(2)
	}

	geoClient, err := geoip.New(*proxyURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "posture apply:", err)
		os.Exit(2)
	}
	ports := app.PosturePorts{
		GeoIP:  geoClient,
		System: system.New(),
		Backup: fs.New(),
	}
	if !*doApply {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		plan, _, err := app.PosturePlan(ctx, ports)
		if err != nil {
			fmt.Fprintln(os.Stderr, "posture apply:", err)
			os.Exit(1)
		}
		if plan.Empty() {
			fmt.Printf("posture: already aligned with %s (no changes)\n", plan.Target)
			return
		}
		fmt.Printf("dry-run target_timezone: %s (pass --apply to execute)\n", plan.Target)
		for _, s := range plan.Steps {
			fmt.Printf("step: %s (%s -> %s)\n", s.Kind, s.From, s.To)
		}
		return
	}
	ports.Progress = postureProgress{
		in: os.Stdin, out: os.Stderr, terminal: isTerminal(os.Stdin), yes: *yes,
		backup: resolvedBackup, force: *force,
	}
	plan, err := app.PostureApply(context.Background(), resolvedBackup, *force, ports)
	if err != nil {
		fmt.Fprintln(os.Stderr, "posture apply:", err)
		os.Exit(1)
	}
	if plan.Empty() {
		fmt.Printf("posture: already aligned with %s (no changes)\n", plan.Target)
		return
	}
	fmt.Printf("posture: applied %d step(s) for %s (backup: %s)\n", len(plan.Steps), plan.Target, resolvedBackup)
}

func runPostureRestore(args []string) {
	fs2 := flag.NewFlagSet("posture restore", flag.ExitOnError)
	backupPath := fs2.String("backup", "", "path to backup file (default: <user config dir>/route-kit/posture-backup.json)")
	mustParse(fs2, args)
	resolvedBackup, err := resolveBackupPath(*backupPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "posture restore:", err)
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	state, err := app.PostureRestore(ctx, resolvedBackup, app.PosturePorts{
		System: system.New(),
		Backup: fs.New(),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "posture restore:", err)
		os.Exit(1)
	}
	fmt.Printf("posture: restored timezone=%s auto_timezone=%v location_services=%v (backup: %s)\n", state.Timezone, state.AutoTimezone, state.LocationServices, resolvedBackup)
}

func resolveBackupPath(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve default backup dir: %w", err)
	}
	return filepath.Join(dir, "route-kit", "posture-backup.json"), nil
}
