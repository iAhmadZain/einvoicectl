package rules

import (
	"reflect"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

func fakeRule(id string, sev Severity, o Outcome, profiles ...Profile) Rule {
	r := testRule(id)
	r.Severity = sev
	if len(profiles) > 0 {
		r.Profiles = profiles
	}
	r.Check = func(*ubl.Doc, Profile) Outcome { return o }
	return r
}

func failing(id string, sev Severity, locations ...string) Outcome {
	o := Outcome{Status: Fail}
	for _, l := range locations {
		o.Findings = append(o.Findings, Finding{RuleID: id, Severity: sev, Message: "m", Location: l})
	}
	return o
}

func TestRunOrdersFindingsAndCounts(t *testing.T) {
	useCatalog(t,
		fakeRule("EINV-S-002", SeverityWarning, failing("EINV-S-002", SeverityWarning, "/a")),
		fakeRule("EINV-S-003", SeverityError, failing("EINV-S-003", SeverityError, "/b", "/a")),
		fakeRule("EINV-S-004", SeverityError, Outcome{Status: Skipped, SkipReason: "r4"}),
		fakeRule("EINV-S-001", SeverityError, Outcome{Status: Skipped, SkipReason: "r1"}),
		fakeRule("EINV-CO-010", SeverityError, failing("EINV-CO-010", SeverityError, "/z")),
		fakeRule("EINV-S-005", SeverityError, Outcome{Status: Pass}),
		fakeRule("EINV-S-006", SeverityError, Outcome{Status: Pass}, ZATCA),
	)
	d := &ubl.Doc{Duplicates: []ubl.DuplicateHit{{Path: "/y", Count: 2}, {Path: "/x", Count: 3}}}

	findings, skipped, sum := Run(d, EN16931)

	var got []string
	for _, f := range findings {
		got = append(got, f.RuleID+" "+string(f.Severity)+" "+f.Location)
	}
	want := []string{
		"EINV-P-001 error /x",
		"EINV-P-001 error /y",
		"EINV-CO-010 error /z",
		"EINV-S-003 error /a",
		"EINV-S-003 error /b",
		"EINV-S-002 warning /a",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findings\n got %q\nwant %q", got, want)
	}
	if want := []SkippedRule{{"EINV-S-001", "r1"}, {"EINV-S-004", "r4"}}; !reflect.DeepEqual(skipped, want) {
		t.Fatalf("skipped %+v", skipped)
	}
	wantSum := Summary{Errors: 5, Warnings: 1, RulesRun: 6, RulesEvaluated: 4, RulesSkipped: 2, RulesImplemented: 7}
	if sum != wantSum {
		t.Fatalf("summary %+v, want %+v", sum, wantSum)
	}
}

func TestRunSlicesAreNeverNil(t *testing.T) {
	useCatalog(t)
	findings, skipped, _ := Run(&ubl.Doc{}, EN16931)
	if findings == nil || skipped == nil {
		t.Fatalf("nil slice: %v %v", findings, skipped)
	}
}

func TestParseGuardMessage(t *testing.T) {
	useCatalog(t)
	findings, _, _ := Run(&ubl.Doc{Duplicates: []ubl.DuplicateHit{{Path: "/ubl:Invoice/cbc:ID", Count: 2}}}, EN16931)
	want := Finding{RuleID: "EINV-P-001", Severity: SeverityError, Location: "/ubl:Invoice/cbc:ID",
		Message: "element appears 2 times but may appear once; only the first was checked"}
	if len(findings) != 1 || findings[0] != want {
		t.Fatalf("%+v", findings)
	}
}

func TestRunProfiles(t *testing.T) {
	useCatalog(t,
		fakeRule("EINV-S-001", SeverityError, Outcome{Status: Pass}, EN16931),
		fakeRule("EINV-S-002", SeverityError, Outcome{Status: Pass}, ZATCA),
	)
	// EN 16931 rules also apply to ZATCA documents, not the other way round.
	for p, want := range map[Profile]int{EN16931: 1, ZATCA: 2} {
		if _, _, sum := Run(&ubl.Doc{}, p); sum.RulesRun != want {
			t.Errorf("%s ran %d rules, want %d", p, sum.RulesRun, want)
		}
	}
}

func TestResolve(t *testing.T) {
	cases := []struct {
		custom, profileID, requested string
		want                         Profile
	}{
		{"", "", "auto", EN16931},
		{"urn:cen.eu:en16931:2017", "", "auto", EN16931},
		{"urn:example:ZATCA:synthetic", "", "auto", ZATCA},
		{"", "reporting:1.0", "auto", EN16931}, // not used until confirmed (T2.0)
		{"urn:zatca", "", "en16931", EN16931},
		{"", "", "zatca", ZATCA},
	}
	for _, c := range cases {
		d := &ubl.Doc{CustomizationID: c.custom, ProfileID: c.profileID}
		if got := Resolve(d, c.requested); got != c.want {
			t.Errorf("Resolve(%q, %q) = %s, want %s", c.custom, c.requested, got, c.want)
		}
	}
}
