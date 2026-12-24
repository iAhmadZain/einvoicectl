package main

import (
	"bytes"
	"encoding/json"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/rules"
)

func exec(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, strings.NewReader(""), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestResolveVersion(t *testing.T) {
	info := func(v string) *debug.BuildInfo { return &debug.BuildInfo{Main: debug.Module{Version: v}} }
	cases := []struct {
		name, ldflags string
		info          *debug.BuildInfo
		want          string
	}{
		{"ldflags wins", "1.2.3", info("v9.9.9"), "1.2.3"},
		{"go install tag", "dev", info("v0.1.0"), "0.1.0"},
		{"go install prerelease", "dev", info("v0.1.0-rc1"), "0.1.0-rc1"},
		{"devel", "dev", info("(devel)"), "dev (devel)"},
		{"empty", "dev", info(""), "dev (devel)"},
		{"no build info", "dev", nil, "dev (devel)"},
	}
	for _, c := range cases {
		if got := resolveVersion(c.ldflags, c.info); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestVersionCommand(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "1.2.3"

	code, out, errOut := exec("version")
	if code != 0 || out != "1.2.3\n" || errOut != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestRulesCommand(t *testing.T) {
	code, out, errOut := exec("rules")
	if code != 0 || strings.Count(out, "\n") != rules.Count() || !strings.HasPrefix(out, "EINV-S-001  error") || errOut != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestRulesCommandJSON(t *testing.T) {
	code, out, _ := exec("rules", "--json")
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("bad JSON %q: %v", out, err)
	}
	if code != 0 || len(got) != rules.Count() || got[0]["id"] != "EINV-S-001" {
		t.Fatalf("code %d, stdout %q", code, out)
	}
}

func TestUsageErrors(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{nil, "usage:"},
		{[]string{"nope"}, `unknown command "nope"`},
		{[]string{"rules", "extra"}, "takes no arguments"},
		{[]string{"rules", "--nope"}, "unknown flag --nope"},
		{[]string{"version", "extra"}, "takes no arguments"},
	}
	for _, c := range cases {
		code, out, errOut := exec(c.args...)
		if code != 2 || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%q: code %d, stdout %q, stderr %q", c.args, code, out, errOut)
		}
	}
}

func TestNotImplemented(t *testing.T) {
	for _, cmd := range []string{"batch"} {
		code, out, errOut := exec(cmd, "x", "--format", "json")
		if code != 2 || out != "" || !strings.Contains(errOut, cmd+": not implemented yet") {
			t.Errorf("%s: code %d, stdout %q, stderr %q", cmd, code, out, errOut)
		}
	}
}

func TestGuardRecoversPanic(t *testing.T) {
	var errOut bytes.Buffer
	if code := guard(&errOut, func() int { panic("boom") }); code != 3 {
		t.Fatalf("code %d, want 3", code)
	}
	if !strings.Contains(errOut.String(), "internal error: boom") {
		t.Fatalf("stderr %q", errOut.String())
	}
	if code := guard(&errOut, func() int { return 1 }); code != 1 {
		t.Fatalf("code %d, want 1", code)
	}
}

func TestMCPArguments(t *testing.T) {
	for _, args := range [][]string{
		{"mcp", "extra"},
		{"mcp", "--allow-dir"},
		{"mcp", "--allow-dir="},
		{"mcp", "--allow-dir", "no-such-directory"},
		{"mcp", "--port", "1"},
	} {
		var out, errOut strings.Builder
		if code := run(args, strings.NewReader(""), &out, &errOut); code != exitUsage || out.Len() != 0 || errOut.Len() == 0 {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, out.String(), errOut.String())
		}
	}
}

// A client that closes stdin is a clean end.
func TestMCPCloses(t *testing.T) {
	var out, errOut strings.Builder
	if code := run([]string{"mcp"}, strings.NewReader(""), &out, &errOut); code != exitOK || out.Len() != 0 {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
}
