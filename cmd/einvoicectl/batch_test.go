package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// batchLine decodes both kinds of JSONL line: a file row and the summary row.
type batchLine struct {
	Type       string `json:"type"`
	File       string `json:"file"`
	Version    string `json:"version"`
	Profile    string `json:"profile"`
	ParseError string `json:"parse_error"`
	Summary    *struct {
		Errors   int `json:"errors"`
		Warnings int `json:"warnings"`
	} `json:"summary"`
	Findings  []map[string]string `json:"findings"`
	Truncated *struct {
		Omitted int `json:"findings_omitted"`
	} `json:"truncated"`
	Files           int      `json:"files"`
	Readable        int      `json:"readable"`
	ParseErrors     int      `json:"parse_errors"`
	Clean           int      `json:"clean"`
	FilesWithErrors int      `json:"files_with_errors"`
	SkippedEntries  int      `json:"skipped_entries"`
	Errors          int      `json:"errors"`
	Ruleset         string   `json:"ruleset"`
	NotChecked      []string `json:"not_checked"`
}

func fixture(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// batchDir makes a directory with the given files.
func batchDir(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func jsonl(t *testing.T, out string) []batchLine {
	t.Helper()
	var lines []batchLine
	for _, s := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		var l batchLine
		if err := json.Unmarshal([]byte(s), &l); err != nil {
			t.Fatalf("line %q: %v", s, err)
		}
		lines = append(lines, l)
	}
	return lines
}

func mixedDir(t *testing.T) string {
	t.Helper()
	dir := batchDir(t, map[string][]byte{
		"b-bad.xml":    fixture(t, badXML),
		"a-good.xml":   fixture(t, goodXML),
		"C-UPPER.XML":  fixture(t, goodXML),
		"d-broken.xml": []byte("<Invoice"),
		"notes.txt":    []byte("ignored"),
		"._a-good.xml": []byte("macOS metadata"),
	})
	if err := os.Mkdir(filepath.Join(dir, "sub.xml"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "a-good.xml"), filepath.Join(dir, "link.xml")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBatchJSONL(t *testing.T) {
	dir := mixedDir(t)
	code, out, errOut := exec("batch", dir)
	if code != 1 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	if strings.Contains(out, dir) || strings.Contains(out, filepath.Base(dir)) {
		t.Fatalf("output echoes the directory: %s", out)
	}
	lines := jsonl(t, out)
	var names []string
	for _, l := range lines[:len(lines)-1] {
		names = append(names, l.File)
	}
	if got, want := strings.Join(names, ","), "C-UPPER.XML,a-good.xml,b-bad.xml,d-broken.xml"; got != want {
		t.Fatalf("files %q, want %q", got, want)
	}
	good, bad, broken, sum := lines[1], lines[2], lines[3], lines[4]
	if good.Type != "" || good.Profile != "en16931" || good.Version == "" || good.Findings == nil ||
		len(good.Findings) != 0 || good.Summary == nil || good.Truncated == nil || good.NotChecked != nil {
		t.Fatalf("good row %+v", good)
	}
	if bad.Summary.Errors == 0 || len(bad.Findings) == 0 || bad.Findings[0]["rule_id"] == "" || bad.Findings[0]["location"] == "" {
		t.Fatalf("bad row %+v", bad)
	}
	if broken.ParseError == "" || broken.Summary != nil || broken.Findings != nil {
		t.Fatalf("broken row %+v", broken)
	}
	if sum.Type != "summary" || sum.Files != 4 || sum.Readable != 3 || sum.ParseErrors != 1 || sum.Clean != 2 ||
		sum.FilesWithErrors != 1 || sum.SkippedEntries != 3 || sum.Errors != bad.Summary.Errors ||
		len(sum.NotChecked) == 0 || !strings.Contains(sum.Ruleset, "subset: 22 rules") {
		t.Fatalf("summary %+v", sum)
	}

	if code2, out2, _ := exec("batch", dir); code2 != code || out2 != out {
		t.Fatalf("not deterministic:\n%s\n%s", out, out2)
	}
}

func TestBatchText(t *testing.T) {
	code, out, errOut := exec("batch", mixedDir(t), "--format", "text")
	if code != 1 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		"a-good.xml: no findings", "b-bad.xml: ", "d-broken.xml: not read: ", "✗ EINV-",
		"4 files", "not checked:", "XML Schema (XSD)", "not a compliance certificate",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestBatchExitCodes(t *testing.T) {
	good := batchDir(t, map[string][]byte{"g.xml": fixture(t, goodXML)})
	bad := batchDir(t, map[string][]byte{"b.xml": fixture(t, badXML)})
	broken := batchDir(t, map[string][]byte{"x.xml": []byte("not xml")})
	// A warning only: a standard ZATCA invoice whose QR code cannot be decoded.
	z := string(fixture(t, "../../testdata/zatca_good.xml"))
	start := strings.Index(z, `mimeCode="text/plain">`) + len(`mimeCode="text/plain">`)
	end := start + strings.Index(z[start:], "<")
	warn := batchDir(t, map[string][]byte{"w.xml": []byte(strings.Replace(
		z[:start]+"AAAA"+z[end:], `name="0200000"`, `name="0100000"`, 1))})

	for _, c := range []struct {
		dir, failOn string
		want        int
	}{
		{good, "error", 0}, {good, "warning", 0},
		{bad, "error", 1}, {bad, "warning", 1}, {bad, "never", 0},
		{warn, "error", 0}, {warn, "warning", 1},
		// A file that cannot be read is never a clean run.
		{broken, "error", 1}, {broken, "never", 1},
	} {
		if code, out, errOut := exec("batch", c.dir, "--fail-on", c.failOn); code != c.want {
			t.Errorf("%s --fail-on %s: code %d, want %d\n%s%s", c.dir, c.failOn, code, c.want, out, errOut)
		}
	}
}

func TestBatchProfile(t *testing.T) {
	dir := batchDir(t, map[string][]byte{"g.xml": fixture(t, goodXML)})
	_, out, _ := exec("batch", dir, "--profile", "zatca")
	if l := jsonl(t, out)[0]; l.Profile != "zatca" {
		t.Fatalf("%+v", l)
	}
}

func TestBatchTooLargeFileIsARow(t *testing.T) {
	big := make([]byte, ubl.MaxInput+1)
	dir := batchDir(t, map[string][]byte{"a.xml": big, "b.xml": fixture(t, goodXML)})
	code, out, _ := exec("batch", dir)
	lines := jsonl(t, out)
	if code != 1 || len(lines) != 3 || !strings.Contains(lines[0].ParseError, "exceeds 10 MiB") || lines[1].Summary == nil {
		t.Fatalf("code %d\n%s", code, out)
	}
}

func TestBatchUnreadableFileHidesThePath(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read anything")
	}
	dir := batchDir(t, map[string][]byte{"a.xml": fixture(t, goodXML)})
	if err := os.Chmod(filepath.Join(dir, "a.xml"), 0); err != nil {
		t.Fatal(err)
	}
	code, out, _ := exec("batch", dir)
	if code != 1 || strings.Contains(out, dir) || !strings.Contains(jsonl(t, out)[0].ParseError, "permission denied") {
		t.Fatalf("code %d\n%s", code, out)
	}
}

func TestBatchTruncated(t *testing.T) {
	line := "<cac:InvoiceLine></cac:InvoiceLine>"
	xml := strings.Replace(string(fixture(t, goodXML)), "</Invoice>", strings.Repeat(line, 60)+"</Invoice>", 1)
	_, out, _ := exec("batch", batchDir(t, map[string][]byte{"a.xml": []byte(xml)}))
	l := jsonl(t, out)[0]
	if l.Truncated.Omitted == 0 || l.Summary.Errors <= len(l.Findings) {
		t.Fatalf("%s", out)
	}
}

func TestBatchExit2(t *testing.T) {
	two := batchDir(t, map[string][]byte{"a.xml": fixture(t, goodXML), "b.xml": fixture(t, goodXML)})
	empty := batchDir(t, map[string][]byte{"notes.txt": []byte("x")})
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"batch"}, "needs one directory"},
		{[]string{"batch", two, two}, "needs one directory"},
		{[]string{"batch", filepath.Join(empty, "missing")}, "no such file"},
		{[]string{"batch", goodXML}, "not a directory"},
		{[]string{"batch", empty}, "no .xml files"},
		{[]string{"batch", two, "--format", "json"}, "--format must be one of"},
		{[]string{"batch", two, "--profile", "x"}, "--profile must be one of"},
		{[]string{"batch", two, "--fail-on", "x"}, "--fail-on must be one of"},
		{[]string{"batch", two, "--max-files", "0"}, "--max-files must be a positive number"},
		{[]string{"batch", two, "--max-files", "x"}, "--max-files must be a positive number"},
		{[]string{"batch", two, "--max-files", "1"}, "2 .xml files, more than --max-files 1"},
	} {
		if code, out, errOut := exec(c.args...); code != 2 || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%q: code %d, stdout %q, stderr %q", c.args, code, out, errOut)
		}
	}
	if code, out, _ := exec("batch", two, "--max-files", "2"); code != 0 || len(jsonl(t, out)) != 3 {
		t.Errorf("at the limit: code %d\n%s", code, out)
	}
}

func TestBatchWriteFailureIsInternal(t *testing.T) {
	dir := batchDir(t, map[string][]byte{"a.xml": fixture(t, goodXML)})
	for _, format := range []string{"jsonl", "text"} {
		var errOut strings.Builder
		if code := run([]string{"batch", dir, "--format", format}, strings.NewReader(""), brokenWriter{}, &errOut); code != 3 {
			t.Errorf("%s: code %d, stderr %q", format, code, errOut.String())
		}
	}
}
