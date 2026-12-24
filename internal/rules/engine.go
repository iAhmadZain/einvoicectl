package rules

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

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

// SkippedRule is a rule that could not be evaluated, and why.
type SkippedRule struct {
	RuleID string `json:"rule_id"`
	Reason string `json:"reason"`
}

// Resolve turns a requested profile ("auto", "en16931" or "zatca") into the
// profile to run. "auto" selects ZATCA only when CustomizationID mentions it;
// ProfileID is not consulted until its values are confirmed (task T2.0).
func Resolve(d *ubl.Doc, requested string) Profile {
	switch Profile(requested) {
	case EN16931, ZATCA:
		return Profile(requested)
	}
	if strings.Contains(strings.ToLower(d.CustomizationID), "zatca") {
		return ZATCA
	}
	return EN16931
}

// applies reports whether r runs for p. EN 16931 rules also apply to ZATCA.
func applies(r Rule, p Profile) bool {
	return slices.Contains(r.Profiles, p) || (p == ZATCA && slices.Contains(r.Profiles, EN16931))
}

// Run evaluates the catalog against d. Parse-guard findings come first; the
// rest are ordered by severity (errors first), rule ID and location. Neither
// returned slice is nil.
func Run(d *ubl.Doc, p Profile) (findings []Finding, skipped []SkippedRule, s Summary) {
	findings, skipped = []Finding{}, []SkippedRule{}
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
			findings = append(findings, o.Findings...)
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
	slices.SortFunc(guard, compareFindings)
	findings = append(guard, findings...)

	for _, f := range findings {
		if f.Severity == SeverityError {
			s.Errors++
		} else {
			s.Warnings++
		}
	}
	return findings, skipped, s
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
