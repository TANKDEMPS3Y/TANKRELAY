//go:generate go run ../../tools/winres

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/term"

	"github.com/armanlife/arman-vpn-client/core/internal/desktop"
	"github.com/armanlife/arman-vpn-client/core/internal/logx"
	"github.com/armanlife/arman-vpn-client/core/internal/service"
	"github.com/armanlife/arman-vpn-client/core/internal/update"
	"github.com/armanlife/arman-vpn-client/core/internal/version"
)

func main() {
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintln(out, "Usage: arman-vpn-core [-data-dir DIR] [-config-dir DIR] [-plain] [-verbose]")
		fmt.Fprintln(out, "       arman-vpn-core -tray [-data-dir DIR] [-config-dir DIR]")
		fmt.Fprintln(out, "       arman-vpn-core -app [-data-dir DIR] [-config-dir DIR] [-verbose]   (started by the desktop app)")
		fmt.Fprintln(out, "       arman-vpn-core -update -data-dir DIR [-config-dir DIR]   (a copy started by the app's core, to install an update)")
		fmt.Fprintln(out, "       arman-vpn-core -add-account | -list-accounts | -panel [-data-dir DIR] [-config-dir DIR]")
		fmt.Fprintln(out, "       arman-vpn-core -account-portal [-data-dir DIR] [-config-dir DIR]")
		fmt.Fprintln(out, "       arman-vpn-core -remove-account ID | -test-account ID [-data-dir DIR] [-config-dir DIR]")
		fmt.Fprintln(out, "       arman-vpn-core -set-public-ip IP | -get-public-ip | -check-socks5 HOST:PORT [-data-dir DIR] [-config-dir DIR]")
		fmt.Fprintln(out, "       arman-vpn-core -setup-server USERNAME [-data-dir DIR] [-config-dir DIR]   (install.sh, new Linux servers)")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Without a command, runs the proxy service and its web dashboard (default")
		fmt.Fprintln(out, "http://127.0.0.1:10820) with a status screen in the terminal (-plain prints the")
		fmt.Fprintln(out, "log instead). Settings live in user-data/config.json next to the executable;")
		fmt.Fprintln(out, "routing (routing.enabled, off by default) sends the sites and networks of")
		fmt.Fprintln(out, "routing.region (default ir) directly and everything else through Mozilla.")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "-app runs the service for the desktop app: no tray icon or status screen, the")
		fmt.Fprintln(out, "log in the log file only. It stops on POST /api/app/exit, Ctrl+C, SIGTERM, or")
		fmt.Fprintln(out, "when its standard input (a pipe the app keeps open) ends. Exit status: 0 after")
		fmt.Fprintln(out, "a stop, 1 on an error, 2 on bad arguments, 3 when another copy already serves")
		fmt.Fprintln(out, "the data folder, 4 when another program holds the dashboard address. On a")
		fmt.Fprintln(out, "failure the first line on the standard error is \"app-error: <code> <detail>\".")
		fmt.Fprintln(out)
		flag.PrintDefaults()
	}
	dataDir := flag.String("data-dir", "", "Data folder (default: the desktop app's folder when the core sits beside arman-vpn(.exe), else the \"user-data\" folder next to the executable)")
	configDir := flag.String("config-dir", "", "Optional separate directory for config.json (for example /etc/tank-relay)")
	addAccount := flag.Bool("add-account", false, "Sign in on the terminal and add the account, then exit")
	accountPortal := flag.Bool("account-portal", false, "Start the one-time encrypted account upload portal, then exit")
	listAccounts := flag.Bool("list-accounts", false, "List the accounts with status and quota, then exit")
	removeAccount := flag.String("remove-account", "", "Remove the account with this exact account ID, then exit")
	testAccount := flag.String("test-account", "", "Refresh this account's OAuth token and request a Firefox VPN proxy pass, then exit")
	setPublicIP := flag.String("set-public-ip", "", "Set or clear the public/LAN IP advertised by the account sign-in portal, then exit")
	getPublicIP := flag.Bool("get-public-ip", false, "Print the configured public IP, then exit")
	status := flag.Bool("status", false, "Print the running service's proxy state, account, and data left in a few lines, then exit")
	setLogin := flag.Bool("panel", false, "Set the panel username and password on the terminal (a random one for each left empty), then exit")
	checkSOCKS5 := flag.String("check-socks5", "", "check the real exit IP and country through a local SOCKS5 address host:port")
	setupServer := flag.String("setup-server", "", "Open the dashboard and the proxy to the network (the dashboard login for USERNAME, \"-\" for a random one, and a random proxy login, each with a random password), print the logins, then exit (install.sh runs it on a new server)")
	tray := flag.Bool("tray", false, "Show the tray icon; runs the service in-process unless one is already running")
	app := flag.Bool("app", false, "Run the service for the desktop app (no tray icon or status screen); stops when standard input ends")
	relayLogin := flag.Bool("relay-login", false, "Run only the temporary browser login/transfer API; requires -data-dir and a parent stdin pipe")
	applyUpdate := flag.Bool("update", false, "Install the desktop app's downloaded update (the app's core starts a copy of itself with it; the log goes to the log file)")
	showVersion := flag.Bool("version", false, "Print the version and exit")
	plain := flag.Bool("plain", false, "Print the log instead of the status screen")
	verbose := flag.Bool("verbose", false, "Log CONNECT destinations and debug lines regardless of the config")
	checkQUIC := flag.Bool("check-quic", false, "Try QUIC (HTTP/3) handshakes to Mozilla's proxy servers and to well-known sites, print the results, then exit; tells whether this network lets HTTP/3 through")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Current)
		return
	}
	if *checkQUIC {
		if !runQUICCheck(os.Stdout) {
			os.Exit(1)
		}
		return
	}
	if flag.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments: %s\n", strings.Join(flag.Args(), " "))
		flag.Usage()
		os.Exit(2)
	}

	setPublicIPRequested := false
	removeAccountRequested, testAccountRequested, checkSOCKS5Requested := false, false, false
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "set-public-ip":
			setPublicIPRequested = true
		case "remove-account":
			removeAccountRequested = true
		case "test-account":
			testAccountRequested = true
		case "check-socks5":
			checkSOCKS5Requested = true
		}
	})
	if err := runCommand(commandOptions{
		dataDir:                *dataDir,
		configDir:              *configDir,
		addAccount:             *addAccount,
		accountPortal:          *accountPortal,
		listAccounts:           *listAccounts,
		removeAccount:          *removeAccount,
		removeAccountRequested: removeAccountRequested,
		testAccount:            *testAccount,
		testAccountRequested:   testAccountRequested,
		setPublicIP:            *setPublicIP,
		setPublicIPRequested:   setPublicIPRequested,
		getPublicIP:            *getPublicIP,
		status:                 *status,
		setLogin:               *setLogin,
		checkSOCKS5:            *checkSOCKS5,
		checkSOCKS5Requested:   checkSOCKS5Requested,
		setupServer:            *setupServer,
		tray:                   *tray,
		app:                    *app,
		relayLogin:             *relayLogin,
		update:                 *applyUpdate,
		plain:                  *plain,
		verbose:                *verbose,
	}); err != nil {
		if *addAccount || *accountPortal || *listAccounts || removeAccountRequested || testAccountRequested || checkSOCKS5Requested || setPublicIPRequested || *getPublicIP {
			fmt.Fprintln(os.Stderr, "arman-vpn-core:", logx.Err(err))
		} else {
			logx.Error("%s", logx.Err(err))
		}
		if *app || *relayLogin {
			// The log goes to the file only in this mode; the app reads
			// the reason from the standard error.
			os.Exit(desktop.ReportAppError(os.Stderr, err))
		}
		os.Exit(1)
	}
}

// commandOptions are the parsed command-line options.
type commandOptions struct {
	dataDir                string
	configDir              string
	addAccount             bool
	accountPortal          bool
	listAccounts           bool
	removeAccount          string
	removeAccountRequested bool
	testAccount            string
	testAccountRequested   bool
	setPublicIP            string
	setPublicIPRequested   bool
	getPublicIP            bool
	status                 bool
	setLogin               bool
	checkSOCKS5            string
	checkSOCKS5Requested   bool
	setupServer            string
	tray                   bool
	app                    bool
	relayLogin             bool
	update                 bool
	plain                  bool
	verbose                bool
}

// runCommand runs the requested one-shot command, or the service when no
// command is given.
func runCommand(opts commandOptions) error {
	if opts.removeAccountRequested && strings.TrimSpace(opts.removeAccount) == "" {
		return errors.New("-remove-account requires a nonempty account ID")
	}
	if opts.testAccountRequested && strings.TrimSpace(opts.testAccount) == "" {
		return errors.New("-test-account requires a nonempty account ID or email")
	}
	if opts.checkSOCKS5Requested && strings.TrimSpace(opts.checkSOCKS5) == "" {
		return errors.New("-check-socks5 requires a host:port address")
	}
	commands := 0
	for _, set := range []bool{opts.addAccount, opts.accountPortal, opts.listAccounts, opts.removeAccount != "", opts.testAccount != "", opts.checkSOCKS5Requested, opts.setPublicIPRequested, opts.getPublicIP, opts.status, opts.setLogin, opts.setupServer != "", opts.tray, opts.app, opts.relayLogin, opts.update} {
		if set {
			commands++
		}
	}
	if commands > 1 {
		return errors.New("command modes are exclusive; -app, -tray, and one-shot command flags cannot be combined")
	}
	if (opts.app || opts.relayLogin) && opts.plain {
		return errors.New("-plain applies to the terminal; -app logs to the log file only")
	}
	if opts.relayLogin && (opts.dataDir == "" || opts.configDir != "") {
		return errors.New("-relay-login requires an isolated -data-dir and no -config-dir")
	}
	if opts.relayLogin {
		info, err := os.Stdin.Stat()
		if err != nil || info.Mode()&(os.ModeNamedPipe|os.ModeSocket) == 0 {
			return errors.New("-relay-login requires the login application's stdin pipe")
		}
		// Delete only a child this process creates exclusively, never a caller's
		// existing data directory. EOF cleanup also runs after a GUI crash.
		owned := filepath.Join(opts.dataDir, "data")
		if err := os.Mkdir(owned, 0700); err != nil {
			return fmt.Errorf("creating isolated login data: %w", err)
		}
		defer os.RemoveAll(owned)
		opts.dataDir = owned
	}
	paths, err := service.ResolveDataPathsWithConfig(opts.dataDir, opts.configDir)
	if err != nil {
		return err
	}
	switch {
	case opts.relayLogin:
		logx.SetOutput(io.Discard)
		return desktop.RunRelayLogin(paths)
	case opts.addAccount:
		return runAddAccount(paths)
	case opts.accountPortal:
		return runAccountPortal(paths)
	case opts.status:
		return runStatus(paths, os.Stdout)
	case opts.listAccounts:
		return runListAccounts(paths)
	case opts.removeAccount != "":
		return runRemoveAccount(paths, opts.removeAccount)
	case opts.testAccount != "":
		return runTestAccount(paths, opts.testAccount)
	case opts.checkSOCKS5Requested:
		return runCheckSOCKS5(paths, opts.checkSOCKS5, os.Stdout)
	case opts.setPublicIPRequested:
		return runSetPublicIP(paths, opts.setPublicIP)
	case opts.getPublicIP:
		return runGetPublicIP(paths)
	case opts.setLogin:
		return runPanelLogin(paths)
	case opts.setupServer != "":
		return runSetupServer(paths, opts.setupServer)
	case opts.update:
		// A copy of the core, started apart by the app's core: no console,
		// and nobody reads its output.
		logx.EnableFile(paths.LogDir, false)
		return update.Apply(paths.Dir)
	case opts.app:
		if term.IsTerminal(int(os.Stdin.Fd())) {
			// Typed in a terminal: the app starts it with a pipe.
			fmt.Fprintln(os.Stderr, appInTerminalHint)
		}
		// Standard output and error are pipes the app may never read; a
		// full pipe would block logging, so the log goes to the file only.
		logx.EnableFile(paths.LogDir, false)
		if desktop.StartedWithOwnConsole() {
			// Windows opened a console window for this process (a GUI
			// parent); the app is the window.
			desktop.DetachConsole()
		}
		return desktop.RunApp(paths, opts.verbose)
	case opts.tray:
		if desktop.StartedWithOwnConsole() {
			// Started from Explorer (a shortcut): the tray icon replaces
			// the console window.
			desktop.DetachConsole()
			logx.EnableFile(paths.LogDir, false)
		} else {
			logx.EnableFile(paths.LogDir, true)
		}
		return desktop.RunTray(paths, opts.verbose)
	}
	if !opts.plain {
		// An interactive terminal (including a double-click on Windows)
		// gets the status screen; anything else gets the plain log.
		if shown, err := desktop.RunConsole(paths, opts.verbose); shown {
			return err
		}
	}
	return runConsole(paths, opts.verbose)
}

// appInTerminalHint tells someone who typed -app what that mode is for: it
// waits for the desktop app to turn the proxy on.
const appInTerminalHint = `arman-vpn-core: -app is the desktop app's mode: the proxy stays off until the
app or the panel's power button turns it on, the log goes to user-data/logs
only, and closing this terminal stops it. In a terminal or as a service, run
arman-vpn-core without -app: the proxy is on from the start (-plain prints
the log).`

// runConsole runs the service in the terminal until Ctrl+C or SIGTERM.
func runConsole(paths service.DataPaths, verbose bool) error {
	logx.EnableFile(paths.LogDir, true)
	d, err := service.NewDaemon(paths, verbose)
	if err != nil {
		return err
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	go func() {
		if _, ok := <-signals; ok {
			logx.Info("stopping")
			d.Shutdown()
		}
	}()
	return d.Run()
}
