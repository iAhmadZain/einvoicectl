package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"os"
	osexec "os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

const scriptsDir = "../../scripts/"

// pilotBinary builds einvoicectl once per test for the script to run.
func pilotBinary(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the pilot scripts need bash")
	}
	for _, tool := range []string{"bash", "python3"} {
		if _, err := osexec.LookPath(tool); err != nil {
			t.Skip(tool + " not found")
		}
	}
	// Read the scripts so that the test cache notices when they change.
	for _, f := range []string{"pilot-report.sh", "pilot_report.py", "pilot-sdk-check.sh", "diff_report.py"} {
		fixture(t, scriptsDir+f)
	}
	bin := filepath.Join(t.TempDir(), "einvoicectl")
	if out, err := osexec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return bin
}

type pilot struct {
	code                       int
	log, report, csv, indexCSV string
}

func runPilot(t *testing.T, bin string, env []string, args ...string) pilot {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out")
	cmd := osexec.Command("bash", append([]string{scriptsDir + "pilot-report.sh"}, append(args, "--out", out)...)...)
	cmd.Env = append(os.Environ(), "EINVOICECTL="+bin, "PILOT_SDK_ACCEPT_TERMS=", "PILOT_SDK_ZIP=", "PYTHONDONTWRITEBYTECODE=1")
	cmd.Env = append(cmd.Env, env...)
	log, err := cmd.CombinedOutput()
	p := pilot{log: string(log)}
	if err != nil {
		exit, ok := err.(*osexec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		p.code = exit.ExitCode()
		return p
	}
	p.report = string(fixture(t, filepath.Join(out, "pilot-report.md")))
	p.csv = string(fixture(t, filepath.Join(out, "pilot-findings.csv")))
	p.indexCSV = string(fixture(t, filepath.Join(out, "PRIVATE-invoice-index.csv")))
	return p
}

func pilotDir(t *testing.T) string {
	t.Helper()
	bad := fixture(t, badXML)
	return batchDir(t, map[string][]byte{
		"good.xml":       fixture(t, goodXML),
		"zatca_good.xml": fixture(t, "../../testdata/zatca_good.xml"),
		"bad.xml":        bad,
		"bad-copy.xml":   bad,
	})
}

func records(t *testing.T, s string) [][]string {
	t.Helper()
	r, err := csv.NewReader(strings.NewReader(s)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

var forbiddenWords = regexp.MustCompile(`(?i)\b(valid|compliant|passed zatca)\b`)

func requireIn(t *testing.T, s string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
}

var generatedLine = regexp.MustCompile(`(?m)^Generated: .*$`)

func TestPilotReport(t *testing.T) {
	bin := pilotBinary(t)
	dir := pilotDir(t)
	p := runPilot(t, bin, nil, dir, "--client-label", "Client A")
	if p.code != 0 {
		t.Fatalf("code %d\n%s", p.code, p.log)
	}
	requireIn(t, p.report,
		"Client A", "subset: 22 rules", "not a compliance certificate", "not affiliated with",
		"A clean result means only no findings in the rules we run.",
		"| Invoices received | 4 |", "| Read | 4 |", "| No findings | 2 |", "| With errors | 2 |",
		"## Root causes", "Buyer name is present (EINV-S-007) at cbc:RegistrationName - 2 invoices", "BT-44",
		"## Per invoice", "invoice_004",
		"## What was not checked", "XML Schema (XSD).",
		"## Official ZATCA SDK result - outside our 22-rule subset", "Not run",
		"## Next steps", "a. ", "b. ", "$750",
	)
	if m := forbiddenWords.FindString(p.report + p.csv); m != "" {
		t.Errorf("the report says %q", m)
	}
	for _, s := range []string{p.report, p.csv} {
		for _, name := range []string{"bad-copy", "bad.xml", "good.xml", dir} {
			if strings.Contains(s, name) {
				t.Errorf("leaks %q:\n%s", name, s)
			}
		}
	}
	rows := records(t, p.csv)
	if got := strings.Join(rows[0], ","); got != "invoice,rule_id,severity,xml_path,message,group,owner" {
		t.Fatalf("header %q", got)
	}
	if len(rows) < 3 {
		t.Fatalf("%q", p.csv)
	}
	requireIn(t, p.indexCSV, "invoice_001,bad-copy.xml", "invoice_002,bad.xml")

	again := runPilot(t, bin, nil, dir, "--client-label", "Client A")
	if generatedLine.ReplaceAllString(again.report, "") != generatedLine.ReplaceAllString(p.report, "") ||
		again.csv != p.csv || !generatedLine.MatchString(p.report) {
		t.Errorf("not deterministic")
	}
}

// Client data in the file names and in every value a message can quote.
func TestPilotReportIsAnonymised(t *testing.T) {
	bin := pilotBinary(t)
	const secret = "SECRETCO"
	z := string(fixture(t, "../../testdata/zatca_good.xml"))
	set := func(s, element, value string) string {
		re := regexp.MustCompile(`(<cbc:` + element + `\b[^>]*>)[^<]*(<)`)
		if !re.MatchString(s) {
			t.Fatalf("no element %s", element)
		}
		return re.ReplaceAllString(s, "${1}"+value+"${2}")
	}
	values := z
	for _, element := range []string{"UUID", "DocumentCurrencyCode", "InvoiceTypeCode", "IdentificationCode",
		"TaxInclusiveAmount", "PayableAmount", "TaxableAmount", "Percent", "LineExtensionAmount", "InvoicedQuantity"} {
		values = set(values, element, secret+" x")
	}
	values = set(values, "CompanyID", "977777777777779")
	values = strings.Replace(values, `name="0200000"`, `name="`+secret+`"`, 1)
	dates := set(set(z, "IssueDate", secret), "IssueTime", secret)
	times := set(z, "IssueTime", secret)
	amounts := set(set(z, "TaxInclusiveAmount", "987654.32"), "PayableAmount", "987654.32")
	scheme := strings.Replace(z, "<cbc:ID>VAT</cbc:ID>", "<cbc:ID>"+secret+"</cbc:ID>", 1)

	dir := batchDir(t, map[string][]byte{
		"=" + secret + " values.xml": []byte(values),
		"+" + secret + " dates.xml":  []byte(dates),
		"-" + secret + " times.xml":  []byte(times),
		"@" + secret + " sums.xml":   []byte(amounts),
		secret + " scheme.xml":       []byte(scheme),
		secret + " broken.xml":       []byte("<" + secret + ":a/>"),
		secret + " tags.xml":         []byte("<" + secret + "></b>"),
	})
	p := runPilot(t, bin, nil, dir)
	if p.code != 0 {
		t.Fatalf("code %d\n%s", p.code, p.log)
	}
	for name, s := range map[string]string{"report": p.report, "csv": p.csv} {
		for _, leak := range []string{secret, "977777777777779", "987654", "987,654"} {
			if i := strings.Index(s, leak); i >= 0 {
				t.Errorf("%s leaks %q: …%s", name, leak, s[max(0, i-200):min(len(s), i+80)])
			}
		}
	}
	requireIn(t, p.report, "| Not read | 2 |", "[value]")
	if strings.Contains(p.report, "message withheld") {
		t.Errorf("a message of internal/rules has no template")
	}
	for _, s := range []string{p.csv, p.indexCSV} {
		for _, row := range records(t, s) {
			for _, cell := range row {
				if cell != "" && strings.ContainsRune("=+-@\t\r\n", rune(cell[0])) {
					t.Errorf("formula cell %q", cell)
				}
			}
		}
	}
	requireIn(t, p.indexCSV, "'="+secret+" values.xml")
}

func TestPilotReportClientLabelIsOneLine(t *testing.T) {
	bin := pilotBinary(t)
	p := runPilot(t, bin, nil, pilotDir(t), "--client-label", "A\n## Injected | <b>")
	if p.code != 0 || strings.Contains(p.report, "\n## Injected") || strings.Contains(p.report, "<b>") {
		t.Fatalf("code %d\n%s", p.code, p.report)
	}
}

func TestPilotReportUsage(t *testing.T) {
	bin := pilotBinary(t)
	empty := t.TempDir()
	for _, args := range [][]string{{}, {empty}, {empty, "--profile", "x"}, {empty, "--nope"}} {
		if p := runPilot(t, bin, nil, args...); p.code != 2 {
			t.Errorf("%q: code %d\n%s", args, p.code, p.log)
		}
	}
}

// fakeSDK stands in for the SDK archive and for docker.
func fakeSDK(t *testing.T, dockerInfoFails bool) []string {
	t.Helper()
	dir := t.TempDir()
	archive := filepath.Join(dir, "sdk.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, name := range []string{"install.sh", "Apps/fatoora", "Configuration/config.json"} {
		if _, err := w.Create("zatca-einvoicing-sdk-Java-0-R0/" + name); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	sum := sha256.Sum256(fixture(t, archive))

	// "run" writes a log per input: the first one fails, the others do not.
	docker := `#!/usr/bin/env bash
case "$1" in
info) exit ` + map[bool]string{true: "1", false: "0"}[dockerInfoFails] + ` ;;
build) cat >/dev/null ;;
run)
	for a in "$@"; do case "$a" in *:/in:ro) in="${a%:/in:ro}" ;; *:/out) out="${a%:/out}" ;; esac; done
	printf '%s\n' "$*" >>"` + dir + `/args"
	result=FAILED
	for f in "$in"/*.xml; do
		n=$(basename "$f" .xml)
		{
			[ $result = FAILED ] && printf '%s\n' '[KSA] validation result : FAILED' 'validation errors :' 'CODE : BR-KSA-99, MESSAGE : secret rule text'
			echo "GLOBAL VALIDATION RESULT = $result"
		} >"$out/$n.log"
		result=PASSED
	done ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(docker), 0o700); err != nil {
		t.Fatal(err)
	}
	return []string{
		"PILOT_SDK_ZIP=" + archive,
		"PILOT_SDK_SHA256=" + hex.EncodeToString(sum[:]),
		"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
}

func TestPilotReportSDKSection(t *testing.T) {
	bin := pilotBinary(t)
	p := runPilot(t, bin, fakeSDK(t, false), pilotDir(t))
	if p.code != 0 {
		t.Fatalf("code %d\n%s", p.code, p.log)
	}
	requireIn(t, p.report,
		"## Official ZATCA SDK result - outside our 22-rule subset",
		"| invoice_001 | FAILED | KSA | BR-KSA-99 |", "| invoice_002 | PASSED | - | - |",
		"| SDK result |")
	for _, not := range []string{"secret rule text", "Not run"} {
		if strings.Contains(p.report, not) {
			t.Errorf("report has %q", not)
		}
	}
}

func TestPilotReportSDKCannotRun(t *testing.T) {
	bin := pilotBinary(t)
	good := fakeSDK(t, false)
	for want, env := range map[string][]string{
		"Docker is not available":   fakeSDK(t, true),
		"is not the pinned release": {good[0], "PILOT_SDK_SHA256=00", good[2]},
		"no archive at":             {"PILOT_SDK_ZIP=/no/such.zip", good[2]},
	} {
		p := runPilot(t, bin, env, pilotDir(t))
		if p.code != 0 {
			t.Fatalf("%s: code %d\n%s", want, p.code, p.log)
		}
		requireIn(t, p.report, "Not run: ", want)
	}
}

// The helper pins the same SDK release and image as the differential check.
func TestPilotSDKPinsMatchDiffValidate(t *testing.T) {
	pins := regexp.MustCompile(`(?m)^(ZATCA_IMAGE|ZATCA_SDK_URL|ZATCA_SDK_SHA256)=.*$`)
	want := pins.FindAllString(string(fixture(t, scriptsDir+"diff-validate.sh")), -1)
	helper := string(fixture(t, scriptsDir+"pilot-sdk-check.sh"))
	if len(want) != 3 {
		t.Fatalf("%q", want)
	}
	requireIn(t, helper, want...)
}
