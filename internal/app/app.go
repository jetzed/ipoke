// Package app implements CLI flag parsing, command dispatch, and the interactive menu for IPoke.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/jetzed/ipoke/internal/catalog"
	"github.com/jetzed/ipoke/internal/config"
	"github.com/jetzed/ipoke/internal/diag"
	"github.com/jetzed/ipoke/internal/platform"
	"github.com/jetzed/ipoke/internal/runner"
	"github.com/jetzed/ipoke/internal/version"
)

const defaultDownloadPath = "google-prefixes.txt"

// ErrUsage indicates invalid CLI arguments or an unknown subcommand.
var ErrUsage = errors.New("invalid usage")

// Deps bundles external dependencies so the CLI can be unit-tested cleanly.
type Deps struct {
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	IsTTY      bool
	Getenv     config.LookupFunc
	Backend    platform.Backend
	CmdRunner  runner.CommandRunner
	HTTPClient *http.Client
	Dial       diag.DialFunc
	ExePath    func() (string, error)
}

// Run executes IPoke with the supplied arguments and dependencies.
func Run(ctx context.Context, args []string, deps Deps) error {
	deps = fillDefaultDeps(deps)
	cleanupOldBinary(deps.ExePath)

	cmd, rest, err := splitCommand(args)
	if err != nil {
		writeUsage(deps.Stderr)

		return err
	}

	switch cmd {
	case "version", "--version", "-v":
		_, _ = fmt.Fprintln(deps.Stdout, version.String())

		return nil
	case "help", "--help", "-h":
		writeUsage(deps.Stdout)

		return nil
	case "":
		if !deps.IsTTY {
			writeUsage(deps.Stdout)

			return nil
		}

		cmd = "menu"
	}

	cfg, outPath, uninstallOpts, err := loadConfigWithFlags(rest, deps.Getenv, deps.Stderr)
	if err != nil {
		return err
	}

	client := deps.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: cfg.HTTPTimeout}
	}

	return dispatch(ctx, cmd, cfg, outPath, uninstallOpts, client, deps)
}

func fillDefaultDeps(deps Deps) Deps {
	if deps.Stdin == nil {
		deps.Stdin = os.Stdin
	}

	if deps.Stdout == nil {
		deps.Stdout = os.Stdout
	}

	if deps.Stderr == nil {
		deps.Stderr = os.Stderr
	}

	if deps.Getenv == nil {
		deps.Getenv = os.LookupEnv
	}

	if deps.CmdRunner == nil {
		deps.CmdRunner = runner.ExecRunner{}
	}

	if deps.Backend == nil {
		priv := defaultPrivilegeChecker(deps.CmdRunner)
		deps.Backend = platform.NewDefaultBackend(deps.CmdRunner, priv)
	}

	if deps.ExePath == nil {
		deps.ExePath = os.Executable
	}

	return deps
}

func splitCommand(args []string) (cmd string, flagArgs []string, err error) {
	flagArgs = make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return cmd, append(flagArgs, args[i+1:]...), nil
		}

		if strings.HasPrefix(arg, "-") {
			if (arg == "-v" || arg == "--version" || arg == "-h" || arg == "--help") && cmd == "" {
				return arg, nil, nil
			}

			flagArgs = append(flagArgs, arg)
			if flagTakesValue(arg) && i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}

			continue
		}

		if cmd == "" {
			cmd = strings.ToLower(arg)

			continue
		}

		return "", nil, fmt.Errorf("%w: unexpected argument %q", ErrUsage, arg)
	}

	return cmd, flagArgs, nil
}

func flagTakesValue(arg string) bool {
	return arg == "--prefixes-url" || arg == "-prefixes-url" ||
		arg == "--prefixes-file" || arg == "-prefixes-file" ||
		arg == "--out" || arg == "-out"
}

func loadConfigWithFlags(args []string, lookup config.LookupFunc, errOut io.Writer) (config.Config, string, uninstallOptions, error) {
	cfg, err := config.Load(lookup)
	if err != nil {
		return config.Config{}, "", uninstallOptions{}, err
	}

	fs := flag.NewFlagSet("ipoke", flag.ContinueOnError)
	fs.SetOutput(errOut)

	prefixesURL := fs.String("prefixes-url", cfg.PrefixesURL, "HTTPS URL for the IPv4 prefix list")
	prefixesFile := fs.String("prefixes-file", cfg.PrefixesFile, "optional local IPv4 prefix list file")
	noFetch := fs.Bool("no-fetch", cfg.NoFetch, "disable online fetch; require --prefixes-file")
	outPath := fs.String("out", defaultDownloadPath, "output path for the download command")
	removeRules := fs.Bool("remove-rules", false, "remove active/persistent rules during uninstall")
	keepRules := fs.Bool("keep-rules", false, "keep active/persistent rules during uninstall")

	if err := fs.Parse(args); err != nil {
		return config.Config{}, "", uninstallOptions{}, fmt.Errorf("%w: %w", ErrUsage, err)
	}

	cfg.PrefixesURL = *prefixesURL
	cfg.PrefixesFile = *prefixesFile
	cfg.NoFetch = *noFetch

	if err := cfg.Validate(); err != nil {
		return config.Config{}, "", uninstallOptions{}, err
	}

	return cfg, strings.TrimSpace(*outPath), uninstallOptions{
		removeRules: *removeRules,
		keepRules:   *keepRules,
	}, nil
}

func dispatch(ctx context.Context, cmd string, cfg config.Config, outPath string, uninstallOpts uninstallOptions, client *http.Client, deps Deps) error {
	switch cmd {
	case "start":
		return runStart(ctx, cfg, client, deps)
	case "stop":
		return runStop(ctx, deps)
	case "enable":
		return runEnable(ctx, cfg, client, deps)
	case "disable":
		return runDisable(ctx, deps)
	case "status":
		return runStatus(ctx, deps)
	case "test", "doctor":
		return runTest(ctx, cfg, client, deps)
	case "download":
		return runDownload(ctx, cfg, outPath, client, deps)
	case "install":
		return runInstall(ctx, deps)
	case "update":
		return runUpdate(ctx, client, deps)
	case "uninstall":
		return runUninstall(ctx, uninstallOpts, nil, deps)
	case "menu":
		return runMenu(ctx, cfg, outPath, client, deps)
	default:
		writeUsage(deps.Stderr)

		return fmt.Errorf("%w: unknown command %q", ErrUsage, cmd)
	}
}

func runStart(ctx context.Context, cfg config.Config, client *http.Client, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	loaded, err := catalog.LoadEffective(ctx, cfg, client)
	if err != nil {
		return err
	}

	if loaded.Warning != "" {
		_, _ = fmt.Fprintf(deps.Stderr, "%s %s\n", pal.yellow("[!]"), loaded.Warning)
	}

	if err := deps.Backend.Start(ctx, loaded.Prefixes); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(deps.Stdout, "%s IPoke active on %s (%d subnets from %s).\n",
		pal.green("[+]"), pal.cyan(deps.Backend.Name()), len(loaded.Prefixes), loaded.Source)

	return nil
}

func runStop(ctx context.Context, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	if err := deps.Backend.Stop(ctx); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(deps.Stdout, "%s IPoke stopped on %s. Standard IPv4 routing restored.\n",
		pal.green("[+]"), pal.cyan(deps.Backend.Name()))

	return nil
}

func runEnable(ctx context.Context, cfg config.Config, client *http.Client, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	loaded, err := catalog.LoadEffective(ctx, cfg, client)
	if err != nil {
		return err
	}

	if loaded.Warning != "" {
		_, _ = fmt.Fprintf(deps.Stderr, "%s %s\n", pal.yellow("[!]"), loaded.Warning)
	}

	exePath, _ := deps.ExePath()
	if err := deps.Backend.Enable(ctx, loaded.Prefixes, exePath); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(deps.Stdout, "%s IPoke enabled persistently on %s (%d subnets from %s).\n",
		pal.green("[+]"), pal.cyan(deps.Backend.Name()), len(loaded.Prefixes), loaded.Source)

	return nil
}

func runDisable(ctx context.Context, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	if err := deps.Backend.Disable(ctx); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(deps.Stdout, "%s IPoke disabled and boot persistence removed on %s.\n",
		pal.green("[+]"), pal.cyan(deps.Backend.Name()))

	return nil
}

func runStatus(ctx context.Context, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	st, err := deps.Backend.Status(ctx)
	if err != nil {
		return err
	}

	state := pal.yellow("○ INACTIVE")
	if st.Active {
		state = pal.green(fmt.Sprintf("● ACTIVE (%d subnets blocked)", st.ActiveCount))
	}

	var persistence string
	switch {
	case st.Persistent:
		persistence = pal.green(st.PersistenceDetail)
	case st.PersistenceDetail == "UNKNOWN":
		persistence = pal.red(st.PersistenceDetail)
	default:
		persistence = pal.dim(st.PersistenceDetail)
	}

	_, _ = fmt.Fprintf(deps.Stdout, "%s (%s)\n", pal.bold("IPoke Status"), pal.cyan(st.Platform))
	_, _ = fmt.Fprintf(deps.Stdout, "  Blocking   : %s\n", state)
	_, _ = fmt.Fprintf(deps.Stdout, "  Persistence: %s\n", persistence)

	return nil
}

func runTest(ctx context.Context, cfg config.Config, client *http.Client, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	ruleActive := false
	if st, err := deps.Backend.Status(ctx); err == nil {
		ruleActive = st.Active
	}

	res := diag.Run(ctx, deps.Dial, cfg.DiagTimeout, "", "", ruleActive)

	ipv6Text := pal.red(res.IPv6Detail)
	if res.IPv6OK {
		ipv6Text = pal.green(res.IPv6Detail)
	}

	ipv4Text := pal.yellow(res.IPv4Detail)
	if res.IPv4State == "BLOCKED" {
		ipv4Text = pal.red(res.IPv4Detail)
	}

	_, _ = fmt.Fprintf(deps.Stdout, "IPv6 Reachability : %s\n", ipv6Text)
	_, _ = fmt.Fprintf(deps.Stdout, "IPv4 Enforcement  : %s\n", ipv4Text)
	_, _ = fmt.Fprintf(deps.Stdout, "Prefix Feed       : %s\n", checkFeedStatus(ctx, client, cfg.PrefixesURL, pal))
	_, _ = fmt.Fprintf(deps.Stdout, "Install / PATH    : %s\n", checkInstallStatus(deps.Getenv, pal))

	return nil
}

func checkFeedStatus(ctx context.Context, client *http.Client, feedURL string, pal palette) string {
	if client == nil {
		return pal.dim("skipped")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, feedURL, nil)
	if err != nil {
		return pal.red(err.Error())
	}

	resp, err := client.Do(req)
	if err != nil {
		return pal.red("unreachable")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= http.StatusBadRequest {
		return pal.red(resp.Status)
	}

	return pal.green("OK (" + resp.Status + ")")
}

func checkInstallStatus(getenv config.LookupFunc, pal palette) string {
	dir, err := installDir(getenv)
	if err != nil {
		return pal.dim(err.Error())
	}

	dst := filepath.Join(dir, binaryName())
	if _, statErr := os.Stat(dst); statErr != nil {
		return pal.yellow("not installed")
	}

	pathEnv, _ := getenv("PATH")
	for entry := range strings.SplitSeq(pathEnv, string(os.PathListSeparator)) {
		if strings.EqualFold(strings.TrimRight(entry, `\/`), strings.TrimRight(dir, `\/`)) ||
			(runtime.GOOS != "windows" && strings.TrimRight(entry, `/`) == strings.TrimRight(dir, `/`)) {
			return pal.green("installed & in PATH (" + dst + ")")
		}
	}

	return pal.yellow("installed, not in current PATH (" + dst + ")")
}

func runDownload(ctx context.Context, cfg config.Config, outPath string, client *http.Client, deps Deps) error {
	pal := newPalette(deps.IsTTY, deps.Getenv)

	if outPath == "" {
		outPath = defaultDownloadPath
	}

	prefixes, err := catalog.DownloadTo(ctx, client, cfg.PrefixesURL, outPath)
	if err != nil {
		return err
	}

	absPath := outPath
	if resolved, err := filepath.Abs(outPath); err == nil {
		absPath = resolved
	}

	_, _ = fmt.Fprintf(deps.Stdout, "%s Downloaded %d prefixes to %s.\n",
		pal.green("[+]"), len(prefixes), pal.cyan(absPath))

	return nil
}

func writeUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `IPoke - Force Google services over IPv6 by rejecting Google Core IPv4 subnets.

Usage:
  ipoke [command] [flags]

Commands:
  start      Apply IPv4 block rules immediately
  stop       Remove IPv4 block rules immediately
  enable     Enable persistent blocking across reboots
  disable    Remove boot persistence and unblock IPv4
  status     Show current blocking and persistence state
  test       Test IPv6, IPv4, feed, and install status (alias: doctor)
  download   Save the remote prefix list to a local file (--out)
  install    Install ipoke into user bin & PATH
  update     Update installed ipoke (self-copy or download latest release)
  uninstall  Remove ipoke from the user binary directory and PATH
  menu       Launch interactive console menu (default on interactive TTY)
  version    Show version metadata
  help       Show this help text

Flags:
  --prefixes-url <url>     Override HTTPS URL for google-prefixes.txt
  --prefixes-file <path>   Local IPv4 prefix file (fallback or offline mode)
  --no-fetch               Skip online download; requires --prefixes-file
  --out <path>             Output file path for download (default: google-prefixes.txt)
  --remove-rules           Remove active/persistent rules during uninstall
  --keep-rules             Keep active/persistent rules during uninstall
`)
}
