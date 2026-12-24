// Package report builds the result of a check and renders it.
package report

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/iAhmadZain/einvoicectl/internal/rules"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

const (
	tool     = "einvoicectl"
	pinned   = "en16931-1.3.17+zatca"
	hashNote = "hash of the input bytes for identification only; not the ZATCA invoice hash"
	maxText  = 160
)

var notChecked = []string{
	"ZATCA invoice hash, cryptographic stamp and ECDSA signature: QR tags 6–9 are checked for presence only.",
	"XML Schema (XSD).",
	"Schematron/XPath evaluation and all EN 16931 rules outside docs/rules.md.",
	"ZATCA BR-KSA rules other than those named in docs/rules.md.",
	"Peppol BIS or other CIUS rules; CII syntax; UBL CreditNote-2 root.",
	"Submission, clearance or reporting to Fatoora, Peppol, KSeF, SDI or any tax authority.",
	"VAT category arithmetic (BR-S/E/Z/AE/O and variants).",
	"Line amounts against quantity × price, and allowance and charge totals against their entries.",
}

// Report is the result of checking one invoice.
type Report struct {
	Tool             string              `json:"tool"`
	Version          string              `json:"version"`
	Ruleset          string              `json:"ruleset"`
	GeneratedAt      string              `json:"generated_at"`
	File             string              `json:"file,omitempty"`
	InputSHA256B64   string              `json:"input_sha256_base64"` // identification of input bytes only
	InputSHA256Note  string              `json:"input_sha256_note"`
	ProfileRequested string              `json:"profile_requested"`
	ProfileResolved  string              `json:"profile_resolved"`
	Root             string              `json:"root"`
	Summary          rules.Summary       `json:"summary"`
	Skipped          []rules.SkippedRule `json:"skipped"`  // never null
	Findings         []rules.Finding     `json:"findings"` // never null
	Truncated        rules.Truncation    `json:"truncated"`
	NotChecked       []string            `json:"not_checked"`
}

// Options are the inputs to New that do not come from the document.
type Options struct {
	File    string // empty for stdin
	Profile string // auto, en16931 or zatca
	Version string
	Now     time.Time
}

// New runs the rules on d. Every string that may carry input is sanitised.
func New(d *ubl.Doc, o Options) Report {
	profile := rules.Resolve(d, o.Profile)
	findings, skipped, summary, truncated := rules.Run(d, profile)
	for i := range findings {
		findings[i].Message = sanitize(findings[i].Message)
		findings[i].Location = sanitize(findings[i].Location)
	}
	for i := range skipped {
		skipped[i].Reason = sanitize(skipped[i].Reason)
	}
	sum := sha256.Sum256(d.Raw)
	return Report{
		Tool:             tool,
		Version:          o.Version,
		Ruleset:          fmt.Sprintf("%s (subset: %d rules)", pinned, rules.Count()),
		GeneratedAt:      o.Now.UTC().Format(time.RFC3339),
		File:             sanitize(o.File),
		InputSHA256B64:   base64.StdEncoding.EncodeToString(sum[:]),
		InputSHA256Note:  hashNote,
		ProfileRequested: o.Profile,
		ProfileResolved:  string(profile),
		Root:             sanitize(d.Root),
		Summary:          summary,
		Skipped:          skipped,
		Findings:         findings,
		Truncated:        truncated,
		NotChecked:       slices.Clone(notChecked),
	}
}

// sanitize removes control characters (C0, C1 and ESC among them), turns each
// run of line breaks and tabs into one space, and caps the length.
func sanitize(s string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToValidUTF8(s, "\uFFFD") {
		switch {
		case r == '\n' || r == '\r' || r == '\t' || r == '\u2028' || r == '\u2029':
			if !space {
				b.WriteByte(' ')
			}
			space = true
		case unicode.IsControl(r):
		default:
			b.WriteRune(r)
			space = false
		}
	}
	if out := []rune(b.String()); len(out) > maxText {
		return string(out[:maxText-1]) + "…"
	}
	return b.String()
}

// Sanitize makes a string that may carry input safe to echo: no control
// characters, one line, capped length.
func Sanitize(s string) string { return sanitize(s) }

// ExitCode returns 1 if the report has findings at the failOn level ("error",
// "warning" or "never"), else 0.
func ExitCode(r Report, failOn string) int {
	switch {
	case failOn == "never":
		return 0
	case r.Summary.Errors > 0, failOn == "warning" && r.Summary.Warnings > 0:
		return 1
	}
	return 0
}

// WriteJSON writes r as indented JSON.
func WriteJSON(w io.Writer, r Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(r)
}

// WriteText writes one line per finding and skipped rule, then a footer.
func WriteText(w io.Writer, r Report) error {
	var b strings.Builder
	for _, f := range r.Findings {
		mark := "✗"
		if f.Severity == rules.SeverityWarning {
			mark = "!"
		}
		fmt.Fprintf(&b, "%s %s  %s  %s\n", mark, f.RuleID, f.Location, f.Message)
	}
	for _, s := range r.Skipped {
		fmt.Fprintf(&b, "- %s  skipped: %s\n", s.RuleID, s.Reason)
	}
	if n := r.Truncated.FindingsOmitted; n > 0 {
		fmt.Fprintf(&b, "… %s not listed (rules: %s)\n", count(n, "finding"), strings.Join(r.Truncated.RulesTruncated, ", "))
	}
	s := r.Summary
	if len(r.Findings) == 0 {
		fmt.Fprintf(&b, "no findings in %d of %d rules (%d skipped)", s.RulesEvaluated, s.RulesRun, s.RulesSkipped)
	} else {
		fmt.Fprintf(&b, "%s, %s from %s (%d skipped)", count(s.Errors, "error"), count(s.Warnings, "warning"),
			count(s.RulesEvaluated, "rule"), s.RulesSkipped)
	}
	fmt.Fprintf(&b, " · profile %s · %s %s\n", r.ProfileResolved, r.Tool, r.Version)
	_, err := io.WriteString(w, b.String())
	return err
}

func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}
