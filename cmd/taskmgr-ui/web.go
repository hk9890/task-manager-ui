package main

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/hk9890/task-manager-ui/internal/app"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/logging"
	"github.com/hk9890/task-manager-ui/internal/web"
)

// listenWeb opens the port of the web interface. Its login file is in the
// state directory of the app.
func listenWeb(services core.Services, start core.Startup, opts startupOptions, besideTUI bool, addressChanged func()) (*web.Server, error) {
	stateDir, err := logging.AppStateDir()
	if err != nil {
		return nil, err
	}
	return web.Listen(web.Options{
		Services:       services,
		Startup:        start,
		Dir:            filepath.Join(stateDir, "web"),
		Port:           opts.port,
		BesideTUI:      besideTUI,
		AddressChanged: addressChanged,
		NoAutoRefresh:  !opts.autoRefresh,
	})
}

// printLine writes for the operator. A write that fails is ignored: the
// terminal can be gone while the server runs on.
func printLine(w io.Writer, line string) {
	_, _ = fmt.Fprintln(w, line)
}

// runWeb serves the web interface until SIGINT, SIGTERM or SIGHUP, which a
// terminal sends when it closes. Under nohup it outlives its terminal.
func runWeb(services core.Services, start core.Startup, opts startupOptions) error {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)
	// A closing terminal sends SIGHUP more than once, so it stays caught until
	// the process ends.
	hangup := make(chan os.Signal, 1)
	if !signal.Ignored(syscall.SIGHUP) {
		signal.Notify(hangup, syscall.SIGHUP)
	}
	// Without this, a write to a closed pipe on stdout ends the process.
	closedPipe := make(chan os.Signal, 1)
	signal.Notify(closedPipe, syscall.SIGPIPE)
	defer signal.Stop(closedPipe)

	var server *web.Server
	server, err := listenWeb(services, start, opts, false, func() { printLine(opts.stdout, server.URL()) })
	if err != nil {
		return err
	}
	printLine(opts.stdout, server.URL())
	server.Serve()

	var failure error
	select {
	case <-stop:
	case <-hangup:
	case failure = <-server.Failed():
	}
	// From here SIGINT or SIGTERM ends the process at once.
	signal.Stop(stop)
	server.Shutdown(func(line string) { printLine(opts.stdout, line) })
	if failure != nil {
		return fmt.Errorf("the web interface failed: %w", failure)
	}
	return nil
}

// runBoth serves the web interface while the terminal interface runs. A server
// that fails meanwhile logs it, and the terminal interface stays: it can hold
// text that is not saved.
func runBoth(services core.Services, start core.Startup, opts startupOptions) error {
	var redraw func()
	server, err := listenWeb(services, start, opts, true, func() { redraw() })
	if err != nil {
		return err
	}
	defer server.Shutdown(func(line string) { printLine(opts.stdout, line) })

	program, stop, err := newTUI(services, start, opts, server.URL)
	if err != nil {
		return err
	}
	defer stop()
	redraw = func() { program.Send(app.WebURLChangedMsg{}) }

	printLine(opts.stdout, server.URL())
	server.Serve()
	return runTUI(program)
}
