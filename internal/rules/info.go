package rules

import (
	"slices"
	"strings"
)

// Info describes a rule, for listing and explaining it.
type Info struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Family      string    `json:"family"`
	Profiles    []Profile `json:"profiles"`
	Severity    Severity  `json:"severity"`
	Reference   string    `json:"reference"`
	Explanation string    `json:"explanation"`
}

// Info returns r without its check.
func (r Rule) Info() Info {
	return Info{r.ID, r.Title, r.Family, r.Profiles, r.Severity, r.Reference, r.Explanation}
}

// Families returns the rule families, in catalog order.
func Families() []string { return slices.Clone(families) }

// Lookup finds a catalog rule or the parse guard by ID, ignoring case.
func Lookup(id string) (Rule, bool) {
	id = strings.ToUpper(id)
	if guard := ParseGuard(); id == guard.ID {
		return guard, true
	}
	return Find(id)
}
