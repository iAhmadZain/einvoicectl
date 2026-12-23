// Package rules holds the rule types and the shipped rule catalog.
package rules

import (
	"fmt"
	"regexp"
	"slices"
)

//go:generate go run ../../cmd/gen-rules -o ../../docs/rules.md

// catalog is the single registration point for rules, reviewed in diffs.
// Real rules start in W1.
var catalog = []Rule{}

// byID is filled in init, not by its declaration: rule Check funcs call
// newFinding, which reads byID, so "var byID = indexOrPanic(catalog)" would be
// an initialization cycle. init only validates and indexes; it registers nothing.
var byID map[string]Rule

func init() { byID = indexOrPanic(catalog) }

var idFormat = regexp.MustCompile(`^EINV-(S|CO|QR)-\d{3}$`)

// indexOrPanic validates rs and indexes it by ID. A bad catalog is a
// programming error, so it panics.
func indexOrPanic(rs []Rule) map[string]Rule {
	index := make(map[string]Rule, len(rs))
	for _, r := range rs {
		var problem string
		switch {
		case !idFormat.MatchString(r.ID):
			problem = "bad rule ID"
		case r.Check == nil:
			problem = "nil Check"
		case r.Title == "":
			problem = "empty Title"
		case r.Reference == "":
			problem = "empty Reference"
		case r.Explanation == "":
			problem = "empty Explanation"
		}
		if problem != "" {
			panic(fmt.Sprintf("rules: %s: %q", problem, r.ID))
		}
		if _, dup := index[r.ID]; dup {
			panic("rules: duplicate rule ID " + r.ID)
		}
		index[r.ID] = r
	}
	return index
}

// All returns a copy of the catalog.
func All() []Rule { return slices.Clone(catalog) }

// Find returns the rule with the given ID.
func Find(id string) (Rule, bool) {
	r, ok := byID[id]
	return r, ok
}

// newFinding builds a finding for a catalog rule. It panics on an unknown ID so
// that typos surface in tests.
func newFinding(id, message, location string) Finding {
	r, ok := byID[id]
	if !ok {
		panic("rules: unknown rule ID " + id)
	}
	return Finding{RuleID: r.ID, Severity: r.Severity, Message: message, Location: location}
}
