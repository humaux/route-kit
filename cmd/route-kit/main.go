package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/humaux/route-kit/internal/adapter/emit/mihomo"
	"github.com/humaux/route-kit/internal/adapter/fs"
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
	default:
		fmt.Fprintf(os.Stderr, "route-kit: unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: route-kit <version|build|verify>")
	fmt.Fprintln(os.Stderr, "  build  --lock <file> --ai <file> --out <dir>")
	fmt.Fprintln(os.Stderr, "  verify --lock <file> --ai <file> --samples <file>")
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
	out := fs2.String("out", "", "output directory")
	mustParse(fs2, args)
	if *lock == "" || *ai == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "build: --lock, --ai and --out are required")
		os.Exit(2)
	}
	a := fs.New()
	cfg := app.BuildConfig{LockPath: *lock, AIPath: *ai, OutDir: *out}
	ports := app.BuildPorts{
		Lock:     a,
		AI:       a,
		Source:   upstream.New(),
		Emitter:  mihomo.NewEmitter(),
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
	samples := fs2.String("samples", "", "path to first-match.json")
	mustParse(fs2, args)
	if *lock == "" || *ai == "" || *samples == "" {
		fmt.Fprintln(os.Stderr, "verify: --lock, --ai and --samples are required")
		os.Exit(2)
	}
	a := fs.New()
	cfg := app.VerifyConfig{LockPath: *lock, AIPath: *ai, SamplesPath: *samples}
	ports := app.VerifyPorts{
		Lock:    a,
		AI:      a,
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
		fmt.Printf("FAIL host=%s want action=%s set=%q got action=%s set=%q\n",
			m.Sample.Host,
			m.Sample.Action, m.Sample.Set,
			m.Got.Action, m.Got.Set)
	}
	os.Exit(1)
}
