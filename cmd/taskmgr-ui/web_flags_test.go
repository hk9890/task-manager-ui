package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/config"
)

func TestTheInterfaceFlagsReachTheStart(t *testing.T) {
	restoreStyles(t)

	for _, tc := range []struct {
		args []string
		ui   string
		port int
	}{
		{nil, "tui", 8275},
		{[]string{"--ui=tui"}, "tui", 8275},
		{[]string{"--ui=web"}, "web", 8275},
		{[]string{"--ui", "both", "--port", "0"}, "both", 0},
		{[]string{"--ui=web", "taskmgr://acme/issue/acme-1", "--port=9000"}, "web", 9000},
	} {
		var stdout, stderr bytes.Buffer
		var got startupOptions
		code := runWithLogger(tc.args, &stdout, &stderr,
			func(config.LoadOptions) (config.Result, error) { return config.Result{Config: config.Default()}, nil },
			func(_ config.Model, opts startupOptions) error { got = opts; return nil }, nil)
		if code != 0 || got.ui != tc.ui || got.port != tc.port || got.stdout != &stdout {
			t.Errorf("%q: exit %d, ui %q, port %d, want %q and %d (%s)", tc.args, code, got.ui, got.port, tc.ui, tc.port, stderr.String())
		}
	}
}

func TestAWrongInterfaceFlagIsAUsageError(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--ui=gui"}, "--ui must be tui, web or both"},
		{[]string{"--ui="}, "--ui must be tui, web or both"},
		{[]string{"--port=8275"}, "--port is the port of the web interface"},
		{[]string{"--ui=tui", "--port=0"}, "--port is the port of the web interface"},
		{[]string{"--ui=web", "--port=65536"}, "--port must be from 0 to 65535"},
		{[]string{"--ui=web", "--port=-1"}, "--port must be from 0 to 65535"},
		{[]string{"--ui=web", "--port=http"}, "invalid value"},
	} {
		var stderr bytes.Buffer
		if _, code, ok := parseCLI(tc.args, &stderr); ok || code != 2 || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%q: code %d, ok %v, stderr %q, want 2 and %q", tc.args, code, ok, stderr.String(), tc.want)
		}
	}
}

func TestHelpSaysThatTheWebInterfaceIsNotComplete(t *testing.T) {
	var out bytes.Buffer
	printUsage(&out)
	for _, want := range []string{"--ui <interface>", "tui|web|both", "--port <port>", "8275", "not complete"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the help does not say %q:\n%s", want, out.String())
		}
	}
}
