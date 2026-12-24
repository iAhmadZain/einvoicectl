package rules

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// parseGuardID marks a document the parser could not read unambiguously. It is
// not a catalog rule.
const parseGuardID = "EINV-P-001"

// Summary counts what a run did. The parse guard adds to Errors but is not a
// rule.
type Summary struct {
	Errors           int `json:"errors"`
	Warnings         int `json:"warnings"`
	RulesRun         int `json:"rules_run"`       // apply to the profile
	RulesEvaluated   int `json:"rules_evaluated"` // pass + fail
	RulesSkipped     int `json:"rules_skipped"`
	RulesImplemented int `json:"rules_implemented"`
}

// Caps on the findings listed in one run, so that a hostile or badly broken
// document cannot produce unbounded output.
const (
	MaxFindingsPerRule = 25
	MaxFindings        = 200
)

// Truncation says what the caps left out.
type Truncation struct {
	FindingsOmitted int      `json:"findings_omitted"`
	RulesTruncated  []string `json:"rules_truncated"` // never null
}

// SkippedRule is a rule that could not be evaluated, and why.
type SkippedRule struct {
	RuleID string `json:"rule_id"`
	Reason string `json:"reason"`
}

// zatcaProfileID is the business process ZATCA requires (BR-KSA-EN16931-01).
const zatcaProfileID = "reporting:1.0"

// ParseGuard describes EINV-P-001, which the engine reports from the parser's
// findings. It is not one of the catalog rules.
func ParseGuard() Rule {
	return Rule{
		ID:          parseGuardID,
		Title:       "Element that may appear once is repeated",
		Family:      "structure",
		Profiles:    []Profile{EN16931, ZATCA},
		Severity:    SeverityError,
		Reference:   "einvoicectl parse guard",
		Explanation: "An element the rules read as single appears more than once, so only the first was checked. Keep exactly one.",
	}
}

// Resolve turns a requested profile ("auto", "en16931" or "zatca") into the
// profile to run. "auto" selects ZATCA when ProfileID is "reporting:1.0". No
// CustomizationID marker was found in the ZATCA documents, so none is used.
func Resolve(d *ubl.Doc, requested string) Profile {
	switch Profile(requested) {
	case EN16931, ZATCA:
		return Profile(requested)
	}
	if d.ProfileID == zatcaProfileID {
		return ZATCA
	}
	return EN16931
}

// applies reports whether r runs for p. EN 16931 rules also apply to ZATCA.
func applies(r Rule, p Profile) bool {
	return slices.Contains(r.Profiles, p) || (p == ZATCA && slices.Contains(r.Profiles, EN16931))
}

// Run evaluates the catalog against d. Parse-guard findings come first; the
// rest are ordered by severity (errors first), rule ID and location. At most
// MaxFindingsPerRule findings per rule (the first ones in document order) and
// MaxFindings in total are listed; Summary counts all of them. No returned
// slice is nil.
func Run(d *ubl.Doc, p Profile) (findings []Finding, skipped []SkippedRule, s Summary, t Truncation) {
	findings, skipped = []Finding{}, []SkippedRule{}
	omitted := map[string]int{} // rule ID -> findings left out

	// capped counts every finding and returns those within the per-rule cap.
	capped := func(all []Finding) []Finding {
		for _, f := range all {
			if f.Severity == SeverityError {
				s.Errors++
			} else {
				s.Warnings++
			}
		}
		if len(all) > MaxFindingsPerRule {
			omitted[all[0].RuleID] += len(all) - MaxFindingsPerRule
			all = all[:MaxFindingsPerRule]
		}
		return all
	}

	s.RulesImplemented = len(catalog)
	for _, r := range catalog {
		if !applies(r, p) {
			continue
		}
		s.RulesRun++
		switch o := r.Check(d, p); o.Status {
		case Pass:
			s.RulesEvaluated++
		case Fail:
			s.RulesEvaluated++
			findings = append(findings, capped(o.Findings)...)
		case Skipped:
			s.RulesSkipped++
			skipped = append(skipped, SkippedRule{RuleID: r.ID, Reason: o.SkipReason})
		default:
			panic(fmt.Sprintf("rules: %s returned status %q", r.ID, o.Status))
		}
	}
	slices.SortFunc(findings, compareFindings)
	slices.SortFunc(skipped, func(a, b SkippedRule) int { return cmp.Compare(a.RuleID, b.RuleID) })

	guard := make([]Finding, 0, len(d.Duplicates))
	for _, hit := range d.Duplicates {
		guard = append(guard, Finding{
			RuleID:   parseGuardID,
			Severity: SeverityError,
			Message:  fmt.Sprintf("element appears %d times but may appear once; only the first was checked", hit.Count),
			Location: hit.Path,
		})
	}
	findings = append(capped(guard), findings...)
	slices.SortStableFunc(findings[:min(len(guard), MaxFindingsPerRule)], compareFindings)

	if len(findings) > MaxFindings {
		for _, f := range findings[MaxFindings:] {
			omitted[f.RuleID]++
		}
		findings = findings[:MaxFindings]
	}
	t.RulesTruncated = []string{}
	for id, n := range omitted {
		t.FindingsOmitted += n
		t.RulesTruncated = append(t.RulesTruncated, id)
	}
	slices.Sort(t.RulesTruncated)
	return findings, skipped, s, t
}

func compareFindings(a, b Finding) int {
	rank := func(f Finding) int {
		if f.Severity == SeverityError {
			return 0
		}
		return 1
	}
	return cmp.Or(
		cmp.Compare(rank(a), rank(b)),
		cmp.Compare(a.RuleID, b.RuleID),
		cmp.Compare(a.Location, b.Location),
		cmp.Compare(a.Message, b.Message),
	)
}
