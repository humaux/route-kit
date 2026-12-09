package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/humaux/route-kit/internal/adapter/emit/mihomo"
	"github.com/humaux/route-kit/internal/adapter/emit/multi"
	"github.com/humaux/route-kit/internal/adapter/emit/singbox"
	"github.com/humaux/route-kit/internal/adapter/emit/surge"
	"github.com/humaux/route-kit/internal/adapter/fs"
	"github.com/humaux/route-kit/internal/adapter/geoip"
	"github.com/humaux/route-kit/internal/adapter/mihomoapi"
	"github.com/humaux/route-kit/internal/adapter/upstream"
	"github.com/humaux/route-kit/internal/app"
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
	default:
		fmt.Fprintf(os.Stderr, "route-kit: unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: route-kit <version|build|verify|doctor>")
	fmt.Fprintln(os.Stderr, "  build  --lock <file> --ai <file> --webrtc <file> --out <dir>")
	fmt.Fprintln(os.Stderr, "  verify --lock <file> --ai <file> --webrtc <file> --samples <file>")
	fmt.Fprintln(os.Stderr, "  doctor [--mihomo <url>] [--secret <token>] [--proxy <url>] [--raw] [--json]")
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
	webrtc := fs2.String("webrtc", "", "path to webrtc-guard.json")
	out := fs2.String("out", "", "output directory")
	mustParse(fs2, args)
	if *lock == "" || *ai == "" || *webrtc == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "build: --lock, --ai, --webrtc and --out are required")
		os.Exit(2)
	}
	a := fs.New()
	cfg := app.BuildConfig{LockPath: *lock, AIPath: *ai, WebRTCPath: *webrtc, OutDir: *out}
	ports := app.BuildPorts{
		Lock:   a,
		AI:     a,
		WebRTC: a,
		Source: upstream.New(),
		Emitter: multi.New(
			mihomo.NewEmitter(),
			surge.NewEmitter(),
			singbox.NewEmitter(),
		),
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
	webrtc := fs2.String("webrtc", "", "path to webrtc-guard.json")
	samples := fs2.String("samples", "", "path to first-match.json")
	mustParse(fs2, args)
	if *lock == "" || *ai == "" || *webrtc == "" || *samples == "" {
		fmt.Fprintln(os.Stderr, "verify: --lock, --ai, --webrtc and --samples are required")
		os.Exit(2)
	}
	a := fs.New()
	cfg := app.VerifyConfig{LockPath: *lock, AIPath: *ai, WebRTCPath: *webrtc, SamplesPath: *samples}
	ports := app.VerifyPorts{
		Lock:    a,
		AI:      a,
		WebRTC:  a,
		Source:  upstream.New(),
		Samples: a,
	}
	mismatches, err := app.Verify(cfg, ports)
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify:", err)
		os.Exit(1)
	}
	if len(mismatches) == 0 {
		fmt.Println("verify: all samples pass")
		return
	}
	for _, m := range mismatches {
		fmt.Printf("FAIL host=%s ip=%s port=%d want action=%s set=%q got action=%s set=%q\n",
			m.Sample.Host,
			m.Sample.IP,
			m.Sample.Port,
			m.Sample.Action, m.Sample.Set,
			m.Got.Action, m.Got.Set)
	}
	os.Exit(1)
}

func runDoctor(args []string) {
	fs2 := flag.NewFlagSet("doctor", flag.ExitOnError)
	mihomoURL := fs2.String("mihomo", mihomoapi.DefaultBaseURL, "mihomo controller URL")
	secret := fs2.String("secret", "", "mihomo controller bearer secret")
	proxyURL := fs2.String("proxy", "", "HTTP/SOCKS5 proxy URL for GeoIP lookups")
	raw := fs2.Bool("raw", false, "include unredacted egress IPs in local output")
	asJSON := fs2.Bool("json", false, "output report as JSON")
	mustParse(fs2, args)

	geoClient, err := geoip.New(*proxyURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "doctor:", err)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	rep, err := app.Doctor(ctx, app.DoctorConfig{
		Raw:        *raw,
		SystemZone: localTimezone(),
	}, app.DoctorPorts{
		GeoIP:  geoClient,
		Mihomo: mihomoapi.New(*mihomoURL, *secret),
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "doctor:", err)
		os.Exit(1)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			fmt.Fprintln(os.Stderr, "doctor:", err)
			os.Exit(1)
		}
		return
	}
	fmt.Printf("system_timezone: %s\n", rep.SystemTimezone)
	if rep.TimezoneConflict != "" {
		fmt.Printf("egress_timezone: conflict (%s)\n", rep.TimezoneConflict)
	} else {
		fmt.Printf("egress_timezone: %s (aligned=%v)\n", rep.EgressTimezone, rep.TimezoneAligned)
	}
	for _, o := range rep.Egress {
		if *raw && o.IP != "" {
			fmt.Printf("egress[%s]: ip=%s prefix=%s asn=%s country=%s tz=%s\n", o.Source, o.IP, o.Prefix, o.ASN, o.Country, o.Timezone)
		} else {
			fmt.Printf("egress[%s]: prefix=%s asn=%s country=%s tz=%s\n", o.Source, o.Prefix, o.ASN, o.Country, o.Timezone)
		}
	}
	if rep.Mihomo.Reachable {
		fmt.Printf("mihomo: reachable version=%s mode=%s proxies=%d rules=%d\n", rep.Mihomo.Version, rep.Mihomo.Mode, rep.Mihomo.ProxyCount, rep.Mihomo.RuleCount)
	} else {
		fmt.Println("mihomo: unreachable")
	}
}

func localTimezone() string {
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		const marker = "zoneinfo/"
		if idx := strings.Index(target, marker); idx >= 0 {
			return target[idx+len(marker):]
		}
	}
	return time.Now().Location().String()
}
