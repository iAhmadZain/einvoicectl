package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/report"
)

const (
	goodXML = "../../testdata/good.xml"
	badXML  = "../../testdata/bad.xml"
)

func checkJSON(t *testing.T, stdin string, args ...string) (int, report.Report) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(append([]string{"check", "--format", "json"}, args...), strings.NewReader(stdin), &out, &errOut)
	var r report.Report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("code %d, stdout %q, stderr %q: %v", code, out.String(), errOut.String(), err)
	}
	return code, r
}

func TestCheckGood(t *testing.T) {
	code, r := checkJSON(t, "", goodXML)
	if code != 0 || r.Summary.Errors != 0 || r.Summary.Warnings != 0 || r.Summary.RulesEvaluated != 17 {
		t.Fatalf("code %d, summary %+v, findings %+v", code, r.Summary, r.Findings)
	}
	if r.File != goodXML || r.ProfileRequested != "auto" || r.ProfileResolved != "en16931" {
		t.Fatalf("%+v", r)
	}
}

func TestCheckBad(t *testing.T) {
	code, r := checkJSON(t, "", badXML)
	ids := map[string]bool{}
	for _, f := range r.Findings {
		ids[f.RuleID] = true
	}
	if code != 1 || len(ids) < 3 {
		t.Fatalf("code %d, findings %+v", code, r.Findings)
	}
}

func TestCheckTextIsTheDefault(t *testing.T) {
	code, out, errOut := exec("check", goodXML)
	if code != 0 || !strings.HasPrefix(out, "no findings in 17 of 17 rules (0 skipped) · profile en16931") || errOut != "" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestCheckStdin(t *testing.T) {
	b, err := os.ReadFile(goodXML)
	if err != nil {
		t.Fatal(err)
	}
	code, r := checkJSON(t, string(b), "-", "--profile", "zatca")
	if code != 0 || r.File != "" || r.ProfileRequested != "zatca" || r.ProfileResolved != "zatca" || r.Summary.RulesRun != 22 {
		t.Fatalf("code %d, %+v", code, r)
	}
}

func TestCheckFailOn(t *testing.T) {
	for failOn, want := range map[string]int{"error": 1, "warning": 1, "never": 0} {
		if code, _, _ := exec("check", badXML, "--fail-on="+failOn); code != want {
			t.Errorf("--fail-on %s: code %d, want %d", failOn, code, want)
		}
	}
}

func TestCheckExit2(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.xml")
	if err := os.WriteFile(big, bytes.Repeat([]byte(" "), 10<<20+1), 0o600); err != nil {
		t.Fatal(err)
	}
	doctype := "../../internal/ubl/testdata/doctype.xml"
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"check"}, "needs one file"},
		{[]string{"check", goodXML, badXML}, "needs one file"},
		{[]string{"check", goodXML, "--format", "yaml"}, `--format must be one of`},
		{[]string{"check", goodXML, "--profile", "peppol"}, `--profile must be one of`},
		{[]string{"check", goodXML, "--fail-on", "info"}, `--fail-on must be one of`},
		{[]string{"check", goodXML, "--format"}, "--format needs a value"},
		{[]string{"check", filepath.Join(dir, "missing.xml")}, "no such file"},
		{[]string{"check", dir}, "not a regular file"},
		{[]string{"check", big}, "exceeds 10 MiB"},
		{[]string{"check", doctype}, "not accepted"},
		{[]string{"check", "-"}, "not well-formed"},
		// --fail-on never does not hide a document that cannot be read.
		{[]string{"check", doctype, "--fail-on", "never"}, "not accepted"},
	}
	for _, c := range cases {
		code, out, errOut := exec(c.args...)
		if code != 2 || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%q: code %d, stdout %q, stderr %q", c.args, code, out, errOut)
		}
	}
}

func TestCheckErrorsAreSanitized(t *testing.T) {
	var out, errOut bytes.Buffer
	in := "<a\x1b[2J:b xmlns=\"x\"/>"
	code := run([]string{"check", "-"}, strings.NewReader(in), &out, &errOut)
	if code != 2 || strings.Contains(errOut.String(), "\x1b") {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestCheckWriteFailureIsInternal(t *testing.T) {
	var errOut bytes.Buffer
	if code := run([]string{"check", goodXML}, strings.NewReader(""), brokenWriter{}, &errOut); code != 3 {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
}

// The shipped synthetic fixtures, under each profile.
func TestCheckFixtures(t *testing.T) {
	for _, c := range []struct {
		file, profile, resolved       string
		code, run, evaluated, skipped int
	}{
		{"good.xml", "auto", "en16931", 0, 17, 17, 0},
		{"good.xml", "en16931", "en16931", 0, 17, 17, 0},
		{"good.xml", "zatca", "zatca", 0, 22, 19, 3}, // standard invoice, no QR yet
		{"zatca_good.xml", "auto", "zatca", 0, 22, 22, 0},
		{"zatca_good.xml", "en16931", "en16931", 0, 17, 17, 0},
		{"zatca_good.xml", "zatca", "zatca", 0, 22, 22, 0},
		{"bad.xml", "auto", "en16931", 1, 17, 0, 0},
	} {
		code, r := checkJSON(t, "", "../../testdata/"+c.file, "--profile", c.profile)
		s := r.Summary
		if code != c.code || r.ProfileResolved != c.resolved || s.RulesRun != c.run {
			t.Errorf("%s %s: code %d, resolved %s, %+v", c.file, c.profile, code, r.ProfileResolved, s)
		}
		if c.code == 0 && (s.Errors != 0 || s.Warnings != 0 || s.RulesEvaluated != c.evaluated || s.RulesSkipped != c.skipped) {
			t.Errorf("%s %s: %+v %+v", c.file, c.profile, s, r.Findings)
		}
	}
}
