package gx

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
)

const usage = `gx - companion for zmx

Usage:
  gx
  gx <host> [session] [command...] [--labels "k=v ..."] [--no-auto-install]
  gx [a]ttach [--host <ssh-host>] [session] [command...] [--labels "k=v ..."] [--no-auto-install]
  gx root [--host <ssh-host>] [--no-auto-install] [number]
  gx install [host] [--force]
  gx upgrade [host]
  gx configure [host] [--shell bash|zsh|fish --env-hook|--remove-env-hook] [--dry-run]
  gx uninstall [host]
  gx version [host]
  gx list [host] [--short]
  gx kill <session> [host]
  gx doctor [host] [--sessions]
  gx status
  gx completions bash|zsh|fish
  gx host add <name> --hostname <addr> [options]
  gx host edit <name> [options]
  gx host remove <name> [--yes] [--dry-run]
  gx host list
  gx host show <name>
  gx cache prefetch
  gx cache path
  gx cache clear [--keep <version>]
  gx --version
  gx -V
  gx help
  gx guide [section]
  gx --guide [section]

Пустой gx создаёт первую свободную локальную session z.user.N. Именованный
attach работает локально без --host; shorthand gx <host> остаётся удалённым.
Автоматический выбор сначала читает список sessions. Explicit remote session
сохраняет одно-SSH fast path.
`

type App struct {
	stdout    io.Writer
	stderr    io.Writer
	companion *Companion
	cache     *AssetCache
	updates   *updateChecker
	sshConfig *SSHConfigManager
	initErr   error
}

func NewApp(stdin io.Reader, stdout, stderr io.Writer) *App {
	runner := OSRunner{Stdin: stdin, Stdout: stdout, Stderr: stderr}
	cfg := DefaultConfig()
	cache, err := NewAssetCache("", &http.Client{Timeout: assetHTTPTimeout}, os.Getenv("GX_OFFLINE") != "")
	if err != nil {
		return &App{stdout: stdout, stderr: stderr, initErr: err}
	}
	companion, err := NewCompanion(runner, cfg, cache, stdout, stderr)
	app := &App{
		stdout: stdout, stderr: stderr, companion: companion, cache: cache,
		updates: newUpdateChecker(cfg.ZMXVersion), initErr: err,
	}
	if companion != nil {
		app.sshConfig = NewSSHConfigManager(DefaultSSHConfigPath(companion.home))
	}
	return app
}

func newTestApp(stdout, stderr io.Writer, companion *Companion, cache *AssetCache) *App {
	app := &App{stdout: stdout, stderr: stderr, companion: companion, cache: cache}
	if companion != nil {
		app.sshConfig = NewSSHConfigManager(DefaultSSHConfigPath(companion.home))
	}
	return app
}

func (a *App) Run(ctx context.Context, args []string) error {
	if a.initErr != nil {
		return a.initErr
	}
	if len(args) == 0 {
		return a.user(ctx, userArgs{AutoInstall: true})
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, _ = io.WriteString(a.stdout, usage)
		return nil
	}
	if args[0] == "-V" || args[0] == "--version" {
		if len(args) != 1 {
			return usageError("--version takes no arguments")
		}
		fmt.Fprintln(a.stdout, "gx "+GXVersion)
		return nil
	}

	if args[0] == "_complete" {
		return a.complete(ctx, args[1:])
	}
	if args[0] == "completions" {
		if len(args) != 2 {
			return usageError("completions requires bash|zsh|fish")
		}
		script, err := completionScript(args[1])
		if err != nil {
			return err
		}
		_, err = io.WriteString(a.stdout, script)
		return err
	}
	command := args[0]
	if command != "attach" && command != "root" && command != "doctor" && !isAttachShorthand(command) {
		a.updates.notify(ctx, a.stderr)
	}
	switch command {
	case "guide", "--guide":
		if len(args) > 2 {
			return usageError("guide accepts at most one section")
		}
		section := ""
		if len(args) == 2 {
			section = args[1]
		}
		manual, err := russianHelp(section)
		if err != nil {
			return err
		}
		_, err = io.WriteString(a.stdout, manual)
		return err
	case "install":
		host, force, err := parseInstallArgs(args[1:])
		if err != nil {
			return err
		}
		return a.companion.Install(ctx, host, force)
	case "upgrade":
		host, err := optionalHost(args[1:])
		if err != nil {
			return err
		}
		return a.companion.Install(ctx, host, true)
	case "configure":
		host, options, err := parseConfigureArgs(args[1:])
		if err != nil {
			return err
		}
		return a.companion.configureWithOptions(ctx, host, options)
	case "uninstall":
		host, err := optionalHost(args[1:])
		if err != nil {
			return err
		}
		return a.companion.Uninstall(ctx, host)
	case "version":
		host, err := optionalHost(args[1:])
		if err != nil {
			return err
		}
		version, err := a.companion.Version(ctx, host)
		if err == nil {
			fmt.Fprintln(a.stdout, version.Raw)
		}
		return err
	case "list":
		host, short, err := parseHostBool(args[1:], "--short")
		if err != nil {
			return err
		}
		if short {
			return a.companion.installer(host).Run(ctx, `"$HOME/.local/bin/zmx" list --short`)
		}
		return a.companion.List(ctx, host)
	case "kill":
		if len(args) != 2 && len(args) != 3 {
			return usageError("kill requires <session> and optional <host>")
		}
		host := ""
		if len(args) == 3 {
			host = args[2]
			if err := validateHost(host); err != nil {
				return err
			}
		}
		return a.companion.Kill(ctx, args[1], host)
	case "doctor":
		host, sessions, err := parseHostBool(args[1:], "--sessions")
		if err != nil {
			return err
		}
		if err := a.companion.Doctor(ctx, host); err != nil {
			return err
		}
		if err := a.companion.doctorDetails(ctx, host, sessions); err != nil {
			return err
		}
		a.updates.report(ctx, a.stdout)
		return nil
	case "cache":
		return a.runCache(ctx, args[1:])
	case "host":
		return a.runHost(args[1:])
	case "init":
		return usageError("init is not part of gx; use gx root directly")
	case "status":
		if len(args) != 1 {
			return usageError("status takes no arguments")
		}
		return a.status(ctx)
	case "root":
		options, err := parseRootArgs(args[1:])
		if err != nil {
			return err
		}
		return a.root(ctx, options)
	case "attach", "a":
		options, err := parseAttachArgs(args[1:])
		if err != nil {
			return err
		}
		return a.user(ctx, options)
	case "bootstrap", "--upgrade-zmx":
		return usageError("legacy command removed; use install or upgrade")
	default:
		options, err := parseRemoteAttachArgs(args)
		if err != nil {
			return err
		}
		return a.user(ctx, options)
	}
}

func (a *App) beginInteractive() string {
	notice := a.updates.cachedNotice()
	if notice != "" {
		_, _ = io.WriteString(a.stderr, notice)
		recordNotice(notice)
	}
	a.updates.refreshInBackground()
	return notice
}

func (a *App) finishInteractive(previous string) {
	if latest := a.updates.cachedNotice(); latest != "" {
		_, _ = io.WriteString(a.stderr, latest)
		if latest != previous {
			recordNotice(latest)
		}
	}
}

func (a *App) user(ctx context.Context, options userArgs) error {
	notice := a.beginInteractive()
	err := a.companion.User(ctx, options.Target, options.Command)
	if errors.Is(err, errZMXMissing) && options.AutoInstall {
		if options.Target.Host == "" {
			fmt.Fprintln(a.stderr, "gx: zmx is missing locally; installing pinned zmx")
			if installErr := a.companion.Install(ctx, "", false); installErr != nil {
				return fmt.Errorf("auto-install zmx locally: %w", installErr)
			}
		} else {
			fmt.Fprintf(a.stderr, "gx: zmx is missing on %s; installing pinned zmx\n", options.Target.Host)
			if installErr := a.companion.Install(ctx, options.Target.Host, false); installErr != nil {
				return fmt.Errorf("auto-install zmx on %s: %w", options.Target.Host, installErr)
			}
		}
		err = a.companion.User(ctx, options.Target, options.Command)
	}
	a.finishInteractive(notice)
	return err
}

func (a *App) root(ctx context.Context, options rootArgs) error {
	notice := a.beginInteractive()
	err := a.companion.Root(ctx, options.Host, options.Number)
	if errors.Is(err, errZMXMissing) && options.AutoInstall {
		if options.Host == "" {
			fmt.Fprintln(a.stderr, "gx: zmx is missing locally; installing pinned zmx")
			if installErr := a.companion.Install(ctx, "", false); installErr != nil {
				return fmt.Errorf("auto-install zmx locally: %w", installErr)
			}
		} else {
			fmt.Fprintf(a.stderr, "gx: zmx is missing on %s; installing pinned zmx\n", options.Host)
			if installErr := a.companion.Install(ctx, options.Host, false); installErr != nil {
				return fmt.Errorf("auto-install zmx on %s: %w", options.Host, installErr)
			}
		}
		err = a.companion.Root(ctx, options.Host, options.Number)
	}
	a.finishInteractive(notice)
	return err
}

func (a *App) status(ctx context.Context) error {
	fmt.Fprintf(a.stdout, "gx: %s\n", GXVersion)
	fmt.Fprintf(a.stdout, "pinned zmx: %s\n", a.companion.cfg.ZMXVersion)
	fmt.Fprintf(a.stdout, "cache: %s\n", a.cache.Path())
	version, err := a.companion.Version(ctx, "")
	if err != nil {
		fmt.Fprintln(a.stdout, "zmx: missing or not runnable")
		return nil
	}
	fmt.Fprintf(a.stdout, "zmx: %s\n", version.Version)
	return nil
}

type userArgs struct {
	Target      SessionTarget
	Command     []string
	AutoInstall bool
}

func parseAttachArgs(args []string) (userArgs, error) {
	options := userArgs{AutoInstall: true}
	positionals := make([]string, 0, 2)
	hostSet := false
	for index := 0; index < len(args); index++ {
		switch arg := args[index]; arg {
		case "--":
			if len(positionals) > 1 {
				return userArgs{}, usageError("attach accepts at most one session before --")
			}
			options.Command = append(options.Command, args[index+1:]...)
			index = len(args)
		case "--labels":
			if index+1 >= len(args) {
				return userArgs{}, usageError("--labels requires a value")
			}
			index++
			options.Target.Labels = args[index]
		case "--no-auto-install":
			options.AutoInstall = false
		case "--host":
			if hostSet {
				return userArgs{}, usageError("attach accepts --host at most once")
			}
			if index+1 >= len(args) || strings.HasPrefix(args[index+1], "--") {
				return userArgs{}, usageError("attach --host requires a value")
			}
			index++
			options.Target.Host = args[index]
			hostSet = true
		default:
			positionals = append(positionals, arg)
		}
	}
	if hostSet {
		if err := validateHost(options.Target.Host); err != nil {
			return userArgs{}, err
		}
	}
	if options.Command == nil && len(positionals) > 1 {
		options.Command = append(options.Command, positionals[1:]...)
		positionals = positionals[:1]
	}
	if len(positionals) == 1 {
		target, err := localSessionTarget(positionals[0])
		if err != nil {
			return userArgs{}, err
		}
		options.Target.Session = target.Session
	}
	return options, nil
}

func parseRemoteAttachArgs(args []string) (userArgs, error) {
	if len(args) == 0 {
		return userArgs{}, usageError("remote attach requires a host")
	}
	if err := validateHost(args[0]); err != nil {
		return userArgs{}, err
	}
	options, err := parseAttachArgs(args[1:])
	if err != nil {
		return userArgs{}, err
	}
	if options.Target.Host != "" {
		return userArgs{}, usageError("remote shorthand does not accept --host")
	}
	options.Target.Host = args[0]
	return options, nil
}

type rootArgs struct {
	Host        string
	Number      int
	AutoInstall bool
}

func parseRootArgs(args []string) (rootArgs, error) {
	options := rootArgs{AutoInstall: true}
	hostSet := false
	numberSet := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch arg {
		case "--no-auto-install":
			options.AutoInstall = false
		case "--host":
			if hostSet {
				return rootArgs{}, usageError("root accepts --host at most once")
			}
			if index+1 >= len(args) || strings.HasPrefix(args[index+1], "--") {
				return rootArgs{}, usageError("root --host requires a value")
			}
			index++
			options.Host = args[index]
			hostSet = true
		default:
			if strings.HasPrefix(arg, "-") {
				if number, err := strconv.Atoi(arg); err == nil && number <= 0 {
					return rootArgs{}, usageError("root session number must be a positive integer")
				}
				return rootArgs{}, usageError("unknown root option: " + arg)
			}
			if numberSet {
				return rootArgs{}, usageError("root accepts at most one session number")
			}
			number, err := strconv.Atoi(arg)
			if err != nil || number <= 0 {
				return rootArgs{}, usageError("root session number must be a positive integer")
			}
			options.Number = number
			numberSet = true
		}
	}
	if hostSet {
		if err := validateHost(options.Host); err != nil {
			return rootArgs{}, err
		}
	}
	return options, nil
}

func (a *App) runHost(args []string) error {
	if a.sshConfig == nil {
		return errors.New("ssh config manager is not initialized")
	}
	if len(args) == 0 {
		return usageError("host requires add, edit, remove, list, or show")
	}
	switch args[0] {
	case "list":
		if len(args) != 1 {
			return usageError("host list takes no arguments")
		}
		hosts, err := a.sshConfig.List()
		if err != nil {
			return err
		}
		for _, host := range hosts {
			fmt.Fprintln(a.stdout, host.Name)
		}
		return nil
	case "show":
		if len(args) != 2 {
			return usageError("host show requires <name>")
		}
		entry, err := a.sshConfig.Show(args[1])
		if err != nil {
			return err
		}
		_, err = io.WriteString(a.stdout, formatSSHHostShow(entry))
		return err
	case "add", "edit":
		return a.runHostMutate(args[0], args[1:])
	case "remove":
		return a.runHostRemove(args[1:])
	default:
		return usageError("unknown host command")
	}
}

func (a *App) runHostRemove(args []string) error {
	if len(args) == 0 {
		return usageError("host remove requires <name>")
	}
	name := args[0]
	fs := flag.NewFlagSet("gx host remove", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dryRun := fs.Bool("dry-run", false, "show diff without writing")
	yes := fs.Bool("yes", false, "confirm removal")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError(err.Error())
	}
	if fs.NArg() != 0 {
		return usageError("host remove accepts <name> then --dry-run/--yes")
	}
	changed, backup, err := a.sshConfig.Remove(name, SSHWriteOptions{DryRun: *dryRun, Yes: *yes, Diff: a.stdout})
	if err != nil {
		return err
	}
	return a.reportHostWrite(changed, backup, *dryRun)
}

func (a *App) reportHostWrite(changed bool, backup string, dryRun bool) error {
	if dryRun {
		if !changed {
			fmt.Fprintln(a.stdout, "no changes")
		}
		return nil
	}
	if !changed {
		fmt.Fprintln(a.stdout, "no changes")
		return nil
	}
	if backup != "" {
		fmt.Fprintf(a.stdout, "backup: %s\n", backup)
	}
	fmt.Fprintf(a.stdout, "updated %s\n", a.sshConfig.Path)
	return nil
}

func (a *App) runHostMutate(action string, args []string) error {
	if len(args) == 0 {
		return usageError("host " + action + " requires <name>")
	}
	name := args[0]
	fs := flag.NewFlagSet("gx host "+action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	hostname := fs.String("hostname", "", "HostName")
	user := fs.String("user", "", "User")
	port := fs.String("port", "", "Port")
	identity := fs.String("identity", "", "IdentityFile")
	proxyJump := fs.String("proxy-jump", "", "ProxyJump")
	dryRun := fs.Bool("dry-run", false, "show diff without writing")
	yes := fs.Bool("yes", false, "confirm destructive or adopt writes")
	adopt := fs.Bool("adopt", false, "move an existing unmanaged Host into the gx block")
	if err := fs.Parse(args[1:]); err != nil {
		return usageError(err.Error())
	}
	if fs.NArg() != 0 {
		return usageError("host " + action + " accepts <name> then options")
	}

	var fields SSHHostFields
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "hostname":
			v := *hostname
			fields.HostName = &v
		case "user":
			v := *user
			fields.User = &v
		case "port":
			v := *port
			fields.Port = &v
		case "identity":
			v := *identity
			fields.IdentityFile = &v
		case "proxy-jump":
			v := *proxyJump
			fields.ProxyJump = &v
		}
	})

	opts := SSHWriteOptions{DryRun: *dryRun, Yes: *yes, Adopt: *adopt, Diff: a.stdout}
	var (
		changed bool
		backup  string
		err     error
	)
	switch action {
	case "add":
		changed, backup, err = a.sshConfig.Add(name, fields, opts)
	case "edit":
		changed, backup, err = a.sshConfig.Edit(name, fields, opts)
	}
	if err != nil {
		return err
	}
	return a.reportHostWrite(changed, backup, *dryRun)
}

func (a *App) runCache(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return usageError("cache requires prefetch, path, or clear")
	}
	switch args[0] {
	case "path":
		if len(args) != 1 {
			return usageError("cache path takes no arguments")
		}
		fmt.Fprintln(a.stdout, a.cache.Path())
		return nil
	case "prefetch":
		if len(args) != 1 {
			return usageError("cache prefetch takes no arguments")
		}
		platforms := make([]Platform, 0, len(a.companion.cfg.Assets))
		for platform := range a.companion.cfg.Assets {
			platforms = append(platforms, platform)
		}
		slices.SortFunc(platforms, func(a, b Platform) int {
			if c := cmp.Compare(a.OS, b.OS); c != 0 {
				return c
			}
			return cmp.Compare(a.Arch, b.Arch)
		})
		for _, platform := range platforms {
			if _, err := a.cache.Binary(ctx, a.companion.cfg.ZMXVersion, platform, a.companion.cfg.Assets[platform]); err != nil {
				return err
			}
			fmt.Fprintf(a.stdout, "cached %s/%s\n", platform.OS, platform.Arch)
		}
		return nil
	case "clear":
		keep := ""
		if len(args) == 3 && args[1] == "--keep" {
			keep = args[2]
		} else if len(args) != 1 {
			return usageError("cache clear accepts optional --keep <version>")
		}
		return a.cache.Clear(ctx, keep)
	default:
		return usageError("unknown cache command")
	}
}

func parseInstallArgs(args []string) (string, bool, error) {
	host := ""
	force := false
	for _, arg := range args {
		if arg == "--force" {
			force = true
		} else if strings.HasPrefix(arg, "-") || host != "" {
			return "", false, usageError("install accepts optional <host> and --force")
		} else {
			host = arg
		}
	}
	if host != "" {
		if err := validateHost(host); err != nil {
			return "", false, err
		}
	}
	return host, force, nil
}

func optionalHost(args []string) (string, error) {
	if len(args) > 1 {
		return "", usageError("command accepts at most one host")
	}
	if len(args) == 1 {
		if err := validateHost(args[0]); err != nil {
			return "", err
		}
		return args[0], nil
	}
	return "", nil
}

func isAttachShorthand(command string) bool {
	switch command {
	case "completions", "_complete", "install", "upgrade", "configure", "uninstall", "version", "list", "kill", "doctor", "cache", "host", "root", "init", "status", "guide", "--guide", "-V", "--version":
		return false
	default:
		return true
	}
}

func usageError(message string) error {
	return fmt.Errorf("%s\n\n%s", message, usage)
}

func parseConfigureArgs(args []string) (string, configureOptions, error) {
	var options configureOptions
	var hosts []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--shell":
			if i+1 >= len(args) {
				return "", options, usageError("--shell requires a value")
			}
			i++
			options.Shell = args[i]
		case "--env-hook":
			options.EnvHook = true
		case "--remove-env-hook":
			options.RemoveEnvHook = true
		case "--dry-run":
			options.DryRun = true
		default:
			hosts = append(hosts, args[i])
		}
	}
	host, err := optionalHost(hosts)
	return host, options, err
}

func parseHostBool(args []string, flag string) (string, bool, error) {
	var hosts []string
	enabled := false
	for _, arg := range args {
		if arg == flag {
			enabled = true
		} else {
			hosts = append(hosts, arg)
		}
	}
	host, err := optionalHost(hosts)
	return host, enabled, err
}
