package rules

import (
	"slices"
	"strings"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// testRule returns a well-formed rule. It never enters the shipped catalog.
func testRule(id string) Rule {
	return Rule{
		ID:          id,
		Title:       "title",
		Family:      "structure",
		Profiles:    []Profile{EN16931},
		Severity:    SeverityError,
		Reference:   "reference",
		Explanation: "explanation",
		Check:       func(*ubl.Doc, Profile) Outcome { return Outcome{Status: Pass} },
	}
}

// useCatalog swaps the package catalog for the duration of one test.
func useCatalog(t *testing.T, rs ...Rule) {
	t.Helper()
	oldCatalog, oldByID := catalog, byID
	t.Cleanup(func() { catalog, byID = oldCatalog, oldByID })
	catalog, byID = rs, indexOrPanic(rs)
}

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		t.Helper()
		r := recover()
		if r == nil {
			t.Fatalf("no panic, want one containing %q", want)
		}
		if msg, ok := r.(string); !ok || !strings.Contains(msg, want) {
			t.Fatalf("panic = %v, want it to contain %q", r, want)
		}
	}()
	f()
}

func TestIndexOrPanicAcceptsValidRules(t *testing.T) {
	got := indexOrPanic([]Rule{testRule("EINV-S-001"), testRule("EINV-CO-010"), testRule("EINV-QR-003")})
	if len(got) != 3 || got["EINV-CO-010"].ID != "EINV-CO-010" {
		t.Fatalf("index = %v", got)
	}
}

func TestIndexOrPanicRejectsBadRules(t *testing.T) {
	cases := []struct {
		name, want string
		edit       func(*Rule)
	}{
		{"nil check", "nil Check", func(r *Rule) { r.Check = nil }},
		{"empty title", "empty Title", func(r *Rule) { r.Title = "" }},
		{"empty reference", "empty Reference", func(r *Rule) { r.Reference = "" }},
		{"empty explanation", "empty Explanation", func(r *Rule) { r.Explanation = "" }},
		{"no profiles", "empty Profiles", func(r *Rule) { r.Profiles = nil }},
		{"unknown profile", "unknown profile", func(r *Rule) { r.Profiles = []Profile{"peppol"} }},
		{"unknown family", "bad Family", func(r *Rule) { r.Family = "other" }},
		{"empty severity", "bad Severity", func(r *Rule) { r.Severity = "" }},
		{"unknown severity", "bad Severity", func(r *Rule) { r.Severity = "info" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := testRule("EINV-S-001")
			c.edit(&r)
			mustPanic(t, c.want, func() { indexOrPanic([]Rule{r}) })
		})
	}
}

func TestIndexOrPanicRejectsDuplicateID(t *testing.T) {
	mustPanic(t, "duplicate rule ID EINV-S-001", func() {
		indexOrPanic([]Rule{testRule("EINV-S-001"), testRule("EINV-S-001")})
	})
}

func TestIDFormat(t *testing.T) {
	for _, id := range []string{"", "EINV-S-1", "EINV-S-0001", "EINV-P-001", "EINV-X-001", "einv-s-001", "EINV-S-001 ", " EINV-S-001", "EINV-S-001\n"} {
		mustPanic(t, "bad rule ID", func() { indexOrPanic([]Rule{testRule(id)}) })
	}
}

func TestShippedCatalogIsValid(t *testing.T) {
	if got := indexOrPanic(catalog); len(got) != len(catalog) || len(byID) != len(catalog) {
		t.Fatalf("index size %d, byID %d, catalog %d", len(got), len(byID), len(catalog))
	}
}

func TestAllReturnsCopy(t *testing.T) {
	useCatalog(t, testRule("EINV-S-001"), testRule("EINV-S-002"))

	got := All()
	got[0].ID = "changed"
	slices.Reverse(got)
	_ = append(got[:1], testRule("EINV-S-003"))

	again := All()
	if len(again) != 2 || again[0].ID != "EINV-S-001" || again[1].ID != "EINV-S-002" {
		t.Fatalf("catalog was modified through All(): %v", again)
	}
}

func TestAllDoesNotExposeTheShippedCatalog(t *testing.T) {
	first := All()
	if len(first) == 0 {
		t.Fatal("empty catalog")
	}
	wantID, wantProfile := first[0].ID, first[0].Profiles[0]
	first[0].ID, first[0].Profiles[0] = "changed", "changed"
	if got := All()[0]; got.ID != wantID || got.Profiles[0] != wantProfile {
		t.Fatalf("catalog was modified through All(): %s %v", got.ID, got.Profiles)
	}
}

func TestFind(t *testing.T) {
	useCatalog(t, testRule("EINV-S-001"))

	if r, ok := Find("EINV-S-001"); !ok || r.ID != "EINV-S-001" {
		t.Fatalf("Find = %v, %v", r.ID, ok)
	}
	if _, ok := Find("EINV-S-999"); ok {
		t.Fatal("Find reported an unknown ID")
	}
}

func TestNewFinding(t *testing.T) {
	r := testRule("EINV-S-001")
	r.Severity = SeverityWarning
	useCatalog(t, r)

	got := newFinding("EINV-S-001", "msg", "/ubl:Invoice")
	want := Finding{RuleID: "EINV-S-001", Severity: SeverityWarning, Message: "msg", Location: "/ubl:Invoice"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestNewFindingPanicsOnUnknownID(t *testing.T) {
	useCatalog(t)
	mustPanic(t, "unknown rule ID EINV-S-404", func() { newFinding("EINV-S-404", "msg", "loc") })
}
