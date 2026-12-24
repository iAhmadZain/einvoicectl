package rules

import (
	"strings"
	"time"

	"github.com/iAhmadZain/einvoicectl/internal/num"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
	"github.com/iAhmadZain/einvoicectl/internal/zatca"
)

const (
	qrLocation = "/ubl:Invoice/cac:AdditionalDocumentReference[cbc:ID='QR']/cac:Attachment/cbc:EmbeddedDocumentBinaryObject"
	qrSpec     = "ZATCA Security Features Implementation Standards v1.2, section 4"
)

// saudiTime is the zone of a time written without "Z" (BR-KSA-70: AST).
var saudiTime = time.FixedZone("AST", 3*60*60)

// parseTimestamp reads an ISO 8601 date-time with or without a zone.
func parseTimestamp(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, saudiTime); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// qrFields returns the decoded QR values by tag, or why there are none.
func qrFields(d *ubl.Doc) (map[int]string, string) {
	if d.QR == nil {
		return nil, "no QR code to read (see EINV-QR-001)"
	}
	fields, err := zatca.DecodeTLV(*d.QR)
	if err != nil {
		return nil, "the QR code cannot be decoded (see EINV-QR-001)"
	}
	values := make(map[int]string, len(fields))
	for _, f := range fields {
		values[f.Tag] = f.Value
	}
	return values, ""
}

func qrRule(id, title, reference, explanation string, check func(*ubl.Doc) Outcome) Rule {
	return Rule{
		ID:          id,
		Title:       title,
		Family:      "qr",
		Profiles:    []Profile{ZATCA},
		Severity:    SeverityError,
		Reference:   reference,
		Explanation: explanation,
		Check: func(d *ubl.Doc, _ Profile) Outcome {
			o := check(d)
			// Fatoora issues the QR code of a standard invoice at clearance and
			// the ZATCA SDK does not validate one.
			if simplified, known := d.IsSimplified(); known && !simplified {
				for i := range o.Findings {
					o.Findings[i].Severity = SeverityWarning
				}
			}
			return o
		},
	}
}

// outcome turns the problems of a QR rule into Pass or Fail.
func outcome(id string, problems []problem) Outcome {
	if len(problems) == 0 {
		return Outcome{Status: Pass}
	}
	o := Outcome{Status: Fail}
	for _, p := range problems {
		o.Findings = append(o.Findings, newFinding(id, p.message, p.location))
	}
	return o
}

func skip(reason string) Outcome { return Outcome{Status: Skipped, SkipReason: reason} }

func ruleQR001() Rule {
	const id = "EINV-QR-001"
	return qrRule(id, "QR code is present and well-formed",
		"ZATCA BR-KSA-27; "+qrSpec+", tags 1–5",
		"Put the base64 TLV payload in the AdditionalDocumentReference whose cbc:ID is QR, with tags 1 to 5: seller name, VAT number, timestamp, total with VAT, VAT total. A standard tax invoice may lack it before clearance, and problems with its QR code are only warnings.",
		func(d *ubl.Doc) Outcome {
			if d.QR == nil {
				if simplified, known := d.IsSimplified(); known && !simplified {
					return skip("standard tax invoice without a QR code: the Fatoora platform adds it at clearance")
				}
				return outcome(id, one(qrLocation, "QR code is missing"))
			}
			fields, err := zatca.DecodeTLV(*d.QR)
			if err != nil {
				return outcome(id, one(qrLocation, "%v", err))
			}
			values := map[int]string{}
			for _, f := range fields {
				values[f.Tag] = f.Value
			}
			var problems []problem
			add := func(format string, args ...any) {
				problems = append(problems, one(qrLocation, format, args...)...)
			}
			for tag := 1; tag <= 5; tag++ {
				v := values[tag]
				if blank(v) {
					add("tag %d is missing or empty", tag)
					continue
				}
				switch tag {
				case 2:
					if !vatNumber.MatchString(v) {
						add("tag 2 (seller VAT number) %q is not 15 digits starting and ending with 3", v)
					}
				case 3:
					if _, ok := parseTimestamp(v); !ok {
						add("tag 3 (timestamp) %q is not an ISO 8601 date-time", v)
					}
				case 4, 5:
					if _, err := num.ParseDecimal(v); err != nil {
						add("tag %d (amount) %q is not a decimal number", tag, v)
					}
				}
			}
			return outcome(id, problems)
		})
}

func ruleQR002() Rule {
	const id = "EINV-QR-002"
	return qrRule(id, "QR code agrees with the invoice",
		qrSpec+", tags 3–5 (BT-2, BT-112, BT-110)",
		"QR tag 4 must equal the total with VAT, tag 5 the VAT total and tag 3 the issue date and time. Generate the QR code from the final invoice values. A time-only difference is a warning, as is any difference on a standard invoice.",
		func(d *ubl.Doc) Outcome {
			values, reason := qrFields(d)
			if values == nil {
				return skip(reason)
			}
			var c calculation
			amount := func(tag int, stated, location, what string) {
				inXML := c.amount(stated, location)
				if blank(values[tag]) {
					c.need("QR tag " + string(rune('0'+tag)))
					return
				}
				inQR := c.amount(values[tag], qrLocation)
				if inXML != nil && inQR != nil && num.Cmp(inXML, inQR) != 0 {
					c.fail(qrLocation, "QR tag %d is %s but %s is %s", tag, values[tag], what, stated)
				}
			}
			amount(4, d.Totals.TaxInclusive, monetaryTotal+"/cbc:TaxInclusiveAmount", "the total with VAT (BT-112)")
			vat := ""
			if t, ok := d.InvoiceTaxTotal(); ok {
				vat = t.TaxAmount
			}
			amount(5, vat, taxTotal+"/cbc:TaxAmount", "the VAT total (BT-110)")

			var warning string
			switch stamp := strings.TrimSpace(values[3]); {
			case stamp == "":
				c.need("QR tag 3")
			case blank(d.IssueDate):
				c.need("/ubl:Invoice/cbc:IssueDate")
			default:
				inQR, ok := parseTimestamp(stamp)
				switch {
				case !ok:
					c.fail(qrLocation, "QR tag 3 %q is not an ISO 8601 date-time", stamp)
				case blank(d.IssueTime):
					if inQR.Format(time.DateOnly) != d.IssueDate {
						c.fail(qrLocation, "QR tag 3 is %s but the issue date is %s", stamp, d.IssueDate)
					}
				default:
					issued, ok := parseTimestamp(d.IssueDate + "T" + d.IssueTime)
					switch {
					case !ok:
						c.fail("/ubl:Invoice/cbc:IssueTime", "issue date and time %q are not a date-time", d.IssueDate+"T"+d.IssueTime)
					case inQR.Equal(issued):
					case inQR.Format(time.DateOnly) == d.IssueDate:
						warning = "QR tag 3 is " + stamp + ": the date matches but the issue time is " + d.IssueTime
					default:
						c.fail(qrLocation, "QR tag 3 is %s but the invoice was issued %sT%s", stamp, d.IssueDate, d.IssueTime)
					}
				}
			}

			o := outcome(id, c.problems)
			if warning != "" {
				f := newFinding(id, warning, qrLocation)
				f.Severity = SeverityWarning
				o.Status, o.Findings = Fail, append(o.Findings, f)
			}
			if o.Status == Pass && c.missing != "" {
				return skip("required input missing: " + c.missing)
			}
			return o
		})
}

func ruleQR003() Rule {
	const id = "EINV-QR-003"
	return qrRule(id, "QR code carries the Phase 2 signature tags",
		qrSpec+", tags 6–9",
		"Phase 2 QR codes need tags 6, 7 and 8 (invoice hash, signature, public key), and simplified invoices also tag 9. Only their presence is checked; nothing is hashed or verified. On a standard invoice a missing tag is a warning.",
		func(d *ubl.Doc) Outcome {
			values, reason := qrFields(d)
			if values == nil {
				return skip(reason)
			}
			simplified, known := d.IsSimplified()
			if !known {
				return skip("invoice subtype unknown: cbc:InvoiceTypeCode @name is not a ZATCA transaction code")
			}
			last := 8
			if simplified {
				last = 9
			}
			var problems []problem
			for tag := 6; tag <= last; tag++ {
				if values[tag] == "" {
					problems = append(problems, one(qrLocation, "tag %d is missing", tag)...)
				}
			}
			return outcome(id, problems)
		})
}
