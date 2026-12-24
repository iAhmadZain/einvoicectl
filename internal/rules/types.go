package rules

import "github.com/iAhmadZain/einvoicectl/internal/ubl"

// Severity is fixed per rule.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Profile selects which rules apply to a document.
type Profile string

const (
	EN16931 Profile = "en16931"
	ZATCA   Profile = "zatca"
)

// Status is the tri-state result of a rule.
type Status string

const (
	Pass    Status = "pass"
	Fail    Status = "fail"
	Skipped Status = "skipped"
)

// Finding is one problem reported by a rule.
type Finding struct {
	RuleID   string   `json:"rule_id"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Location string   `json:"location"`
}

// Outcome is what a rule's Check returns.
type Outcome struct {
	Status     Status
	Findings   []Finding
	SkipReason string // non-empty iff Status == Skipped
}

// Rule describes one check.
type Rule struct {
	ID          string // stable, never reused
	Title       string
	Family      string // "structure" | "arithmetic" | "qr"
	Profiles    []Profile
	Severity    Severity
	Reference   string
	Explanation string // plain language, says what to do
	// Check receives the resolved profile. This deviates from the v2 plan as
	// reviewed (func(*ubl.Doc) Outcome): some checks differ between profiles.
	Check func(*ubl.Doc, Profile) Outcome
}
