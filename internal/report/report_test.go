package report

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/iAhmadZain/einvoicectl/internal/rules"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

var update = flag.Bool("update", false, "rewrite the golden files")

var now = time.Date(2026, 1, 15, 13, 30, 0, 0, time.FixedZone("AST", 3*60*60))

func fromFile(t *testing.T, name string) Report {
	t.Helper()
	d, err := ubl.ParseFile(filepath.Join("..", "..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return New(d, Options{File: name, Profile: "auto", Version: "0.0.0-test", Now: now})
}

// skippedReport is built by hand: none of the shipped rules can skip yet.
func skippedReport(t *testing.T) Report {
	r := fromFile(t, "good.xml")
	r.Skipped = []rules.SkippedRule{{RuleID: "EINV-CO-010", Reason: "required input missing: cac:LegalMonetaryTotal"}}
	r.Summary.RulesRun, r.Summary.RulesSkipped, r.Summary.RulesImplemented = 9, 1, 9
	return r
}

func reports(t *testing.T) map[string]Report {
	return map[string]Report{
		"good":      fromFile(t, "good.xml"),
		"bad":       fromFile(t, "bad.xml"),
		"skipped":   skippedReport(t),
		"truncated": truncatedReport(t),
	}
}

func render(t *testing.T, r Report, format string) string {
	t.Helper()
	var b bytes.Buffer
	write := WriteText
	if format == "json" {
		write = WriteJSON
	}
	if err := write(&b, r); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

var generatedAt = regexp.MustCompile(`"generated_at": "[^"]*"`)

func TestGolden(t *testing.T) {
	for name, r := range reports(t) {
		for ext, format := range map[string]string{"json": "json", "txt": "text"} {
			got := generatedAt.ReplaceAllString(render(t, r, format), `"generated_at": "MASKED"`)
			path := filepath.Join("testdata", name+"."+ext)
			if *update {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("%s differs:\n got:\n%s\nwant:\n%s", path, got, want)
			}
		}
	}
}

func TestNewFillsIdentity(t *testing.T) {
	d, err := ubl.Parse([]byte(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"/>`))
	if err != nil {
		t.Fatal(err)
	}
	d.Raw = []byte("abc")
	r := New(d, Options{Profile: "zatca", Version: "1.2.3", Now: now})
	got := []string{r.Tool, r.Version, r.Ruleset, r.GeneratedAt, r.InputSHA256B64, r.InputSHA256Note, r.ProfileRequested, r.ProfileResolved, r.Root}
	want := []string{"einvoicectl", "1.2.3", "en16931-1.3.17+zatca (subset: 19 rules)", "2026-01-15T10:30:00Z",
		"ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0=",
		"hash of the input bytes for identification only; not the ZATCA invoice hash", "zatca", "zatca", "Invoice"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("field %d = %q, want %q", i, got[i], want[i])
		}
	}
	if len(r.NotChecked) != 6 {
		t.Errorf("not_checked has %d items", len(r.NotChecked))
	}
}

func TestEmptyListsAreArrays(t *testing.T) {
	out := render(t, fromFile(t, "good.xml"), "json")
	for _, want := range []string{`"findings": []`, `"skipped": []`, `"findings_omitted": 0`, `"rules_truncated": []`} {
		if !strings.Contains(out, want) {
			t.Errorf("JSON lacks %s:\n%s", want, out)
		}
	}
}

func TestJSONKeys(t *testing.T) {
	var got map[string]any
	if err := json.Unmarshal([]byte(render(t, fromFile(t, "bad.xml"), "json")), &got); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"tool", "version", "ruleset", "generated_at", "file", "input_sha256_base64", "input_sha256_note",
		"profile_requested", "profile_resolved", "root", "summary", "skipped", "findings", "truncated", "not_checked"} {
		if _, ok := got[k]; !ok {
			t.Errorf("missing key %s", k)
		}
	}
	if len(got) != 15 {
		t.Errorf("%d keys, want 15", len(got))
	}
}

var (
	validWord = regexp.MustCompile(`(?i)\bvalid\b`)
	score     = regexp.MustCompile(`\d+\s*/\s*\d+`)
)

func TestTextNeverClaimsValidityOrScores(t *testing.T) {
	for name, r := range reports(t) {
		out := render(t, r, "text")
		if validWord.MatchString(out) || score.MatchString(out) {
			t.Errorf("%s:\n%s", name, out)
		}
	}
	for _, r := range rules.All() {
		if validWord.MatchString(r.Title + " " + r.Explanation + " " + r.Reference) {
			t.Errorf("%s uses the word", r.ID)
		}
	}
	for _, n := range notChecked {
		if validWord.MatchString(n) {
			t.Errorf("not_checked uses the word: %s", n)
		}
	}
}

func TestSanitize(t *testing.T) {
	cases := map[string]string{
		"plain é ص":                      "plain é ص",
		"a\x1b[31mred\x1b[0m":            "a[31mred[0m",
		"a\x00b\x07c\x7fd\u0085e\u009bf": "abcdef",
		"one\r\ntwo\n\n\nthree\tfour":    "one two three four",
		"a\u2028b\u2029c":                "a b c",
		"bad\xffbyte":                    "bad\uFFFDbyte",
		strings.Repeat("é", 200):         strings.Repeat("é", 159) + "…",
		strings.Repeat("x", 160):         strings.Repeat("x", 160),
	}
	for in, want := range cases {
		got := sanitize(in)
		if got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
		if utf8.RuneCountInString(got) > 160 {
			t.Errorf("sanitize(%q) is too long", in)
		}
	}
}

func TestInputValuesAreSanitized(t *testing.T) {
	d := &ubl.Doc{ID: "1", Root: "Invoice\x1b", TypeCode: "\x1b]0;x\x07\n" + strings.Repeat("9", 500),
		Duplicates: []ubl.DuplicateHit{{Path: "/a\n/b\x1b", Count: 2}}}
	r := New(d, Options{File: "a\x1b[2J\nb.xml", Profile: "auto", Version: "1", Now: now})
	for _, format := range []string{"json", "text"} {
		out := render(t, r, format)
		if strings.Contains(out, "\x1b") || strings.Contains(out, `\u001b`) || strings.Contains(out, strings.Repeat("9", 200)) {
			t.Errorf("%s output not sanitised:\n%q", format, out)
		}
	}
	for _, f := range r.Findings {
		if strings.ContainsAny(f.Message+f.Location, "\n\r\x1b\x07") {
			t.Errorf("%+v", f)
		}
	}
}

func TestExitCode(t *testing.T) {
	cases := []struct {
		errors, warnings int
		failOn           string
		want             int
	}{
		{0, 0, "error", 0}, {1, 0, "error", 1}, {0, 1, "error", 0},
		{0, 1, "warning", 1}, {1, 0, "warning", 1}, {0, 0, "warning", 0},
		{1, 1, "never", 0},
	}
	for _, c := range cases {
		r := Report{Summary: rules.Summary{Errors: c.errors, Warnings: c.warnings}}
		if got := ExitCode(r, c.failOn); got != c.want {
			t.Errorf("%+v: got %d", c, got)
		}
	}
}

// truncatedReport checks a bomb: thousands of repeated singletons.
func truncatedReport(t *testing.T) Report {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" ` +
		`xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" ` +
		`xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">`)
	for range 3000 {
		b.WriteString(`<cac:InvoiceLine><cbc:ID>1</cbc:ID><cbc:ID>2</cbc:ID></cac:InvoiceLine>`)
	}
	b.WriteString(`</Invoice>`)
	d, err := ubl.Parse([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	return New(d, Options{File: "bomb.xml", Profile: "auto", Version: "0.0.0-test", Now: now})
}

func TestBombOutputStaysSmallAndDeterministic(t *testing.T) {
	r := truncatedReport(t)
	out := render(t, r, "json")
	if len(out) > 100_000 || len(r.Findings) > rules.MaxFindings || r.Truncated.FindingsOmitted < 2900 {
		t.Fatalf("%d bytes, %d findings, %d omitted", len(out), len(r.Findings), r.Truncated.FindingsOmitted)
	}
	if again := render(t, truncatedReport(t), "json"); again != out {
		t.Fatal("not deterministic")
	}
}
