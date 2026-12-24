package rules

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/iAhmadZain/einvoicectl/internal/num"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

const (
	artefacts      = "(validation-1.3.17)"
	creditNoteCode = "381" // ZATCA credit notes use the Invoice root
)

func blank(s string) bool { return strings.Trim(s, " \t\r\n") == "" }

// structureRule builds an error-level rule of the structure family. check
// returns the problems it found; none means pass.
func structureRule(id, title, reference, explanation string, check func(*ubl.Doc, Profile) []problem) Rule {
	return Rule{
		ID:          id,
		Title:       title,
		Family:      "structure",
		Profiles:    []Profile{EN16931, ZATCA},
		Severity:    SeverityError,
		Reference:   reference,
		Explanation: explanation,
		Check: func(d *ubl.Doc, p Profile) Outcome {
			problems := check(d, p)
			if len(problems) == 0 {
				return Outcome{Status: Pass}
			}
			o := Outcome{Status: Fail}
			for _, p := range problems {
				o.Findings = append(o.Findings, newFinding(id, p.message, p.location))
			}
			return o
		},
	}
}

type problem struct{ message, location string }

func one(location, format string, args ...any) []problem {
	return []problem{{fmt.Sprintf(format, args...), location}}
}

func ruleS001() Rule {
	return structureRule("EINV-S-001", "Root is a UBL 2.1 Invoice",
		"UBL 2.1 Invoice-2 namespace",
		"The document root must be Invoice in the UBL 2.1 Invoice-2 namespace. Export the invoice as UBL 2.1.",
		func(d *ubl.Doc, _ Profile) []problem {
			if d.Root != "Invoice" || d.RootNS != ubl.NamespaceInvoice {
				return one("/ubl:Invoice", "root element is not a UBL 2.1 Invoice")
			}
			return nil
		})
}

func ruleS002() Rule {
	return structureRule("EINV-S-002", "Invoice number is present",
		"EN16931 BR-02 "+artefacts,
		"Every invoice needs a number in cbc:ID. Set a non-empty invoice number.",
		func(d *ubl.Doc, _ Profile) []problem {
			const loc = "/ubl:Invoice/cbc:ID"
			if blank(d.ID) {
				return one(loc, "invoice number (BT-1) is missing or empty")
			}
			return nil
		})
}

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func ruleS003() Rule {
	return structureRule("EINV-S-003", "Issue date is a real YYYY-MM-DD date",
		"EN16931 BR-03 "+artefacts+"; date format YYYY-MM-DD",
		"Every invoice needs an issue date in cbc:IssueDate. Write it as YYYY-MM-DD and check that the day exists.",
		func(d *ubl.Doc, _ Profile) []problem {
			const loc = "/ubl:Invoice/cbc:IssueDate"
			if blank(d.IssueDate) {
				return one(loc, "issue date (BT-2) is missing or empty")
			}
			if _, err := time.Parse("2006-01-02", d.IssueDate); err != nil || !datePattern.MatchString(d.IssueDate) {
				return one(loc, "issue date (BT-2) %q is not a calendar date in YYYY-MM-DD form", d.IssueDate)
			}
			return nil
		})
}

// transactionCode is the shape of @name under ZATCA (BR-KSA-06, "NNPNESB"): a
// subtype, 01 or 02, followed by five flags.
var transactionCode = regexp.MustCompile(`^0[12][01]{5}$`)

func ruleS004() Rule {
	return structureRule("EINV-S-004", "Invoice type code is in the code list",
		"EN16931 BR-04, BR-CL-01 "+artefacts+"; ZATCA: 381 accepted, @name per BR-KSA-06",
		"cbc:InvoiceTypeCode says what kind of document this is. Use a UNTDID 1001 invoice code such as 388 or 380. Under the zatca profile 381 is also accepted, and a name attribute, if present, must be a 7-digit transaction code such as 0100000.",
		func(d *ubl.Doc, p Profile) []problem {
			const loc = "/ubl:Invoice/cbc:InvoiceTypeCode"
			if blank(d.TypeCode) {
				return one(loc, "invoice type code (BT-3) is missing or empty")
			}
			var problems []problem
			switch {
			case d.TypeCode == creditNoteCode && p != ZATCA:
				problems = one(loc, "381 is a credit-note type code; credit notes are out of scope in v0.1")
			case d.TypeCode != creditNoteCode && !invoiceTypeCodes[d.TypeCode]:
				problems = one(loc, "invoice type code (BT-3) %q is not in the accepted code list", d.TypeCode)
			}
			if p == ZATCA && d.TypeCodeName != "" && !transactionCode.MatchString(d.TypeCodeName) {
				problems = append(problems, one(loc+"/@name", "transaction code %q is not 01 or 02 followed by five 0/1 flags", d.TypeCodeName)...)
			}
			return problems
		})
}

func ruleS005() Rule {
	return structureRule("EINV-S-005", "Currency code is an ISO 4217 code",
		"EN16931 BR-05, BR-CL-04 "+artefacts,
		"cbc:DocumentCurrencyCode names the invoice currency. Use a three-letter upper-case ISO 4217 code such as SAR or EUR.",
		func(d *ubl.Doc, _ Profile) []problem {
			const loc = "/ubl:Invoice/cbc:DocumentCurrencyCode"
			if blank(d.Currency) {
				return one(loc, "invoice currency code (BT-5) is missing or empty")
			}
			if !currencyCodes[d.Currency] {
				return one(loc, "invoice currency code (BT-5) %q is not an ISO 4217 code", d.Currency)
			}
			return nil
		})
}

func ruleS006() Rule {
	return structureRule("EINV-S-006", "Seller name is present",
		"EN16931 BR-06 "+artefacts,
		"The seller's registered name belongs in cac:PartyLegalEntity/cbc:RegistrationName. cac:PartyName does not satisfy this.",
		func(d *ubl.Doc, _ Profile) []problem {
			if blank(d.Supplier.RegistrationName) {
				return one("/ubl:Invoice/cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName",
					"seller name (BT-27) is missing or empty")
			}
			return nil
		})
}

func ruleS007() Rule {
	return structureRule("EINV-S-007", "Buyer name is present",
		"EN16931 BR-07 "+artefacts,
		"The buyer's registered name belongs in cac:PartyLegalEntity/cbc:RegistrationName. cac:PartyName does not satisfy this.",
		func(d *ubl.Doc, _ Profile) []problem {
			if blank(d.Customer.RegistrationName) {
				return one("/ubl:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName",
					"buyer name (BT-44) is missing or empty")
			}
			return nil
		})
}

func ruleS010() Rule {
	return structureRule("EINV-S-010", "Document totals are present",
		"EN16931 BR-12, BR-13, BR-14, BR-15 "+artefacts,
		"cac:LegalMonetaryTotal must carry LineExtensionAmount, TaxExclusiveAmount, TaxInclusiveAmount and PayableAmount. Write each as a plain decimal such as 1150.00.",
		func(d *ubl.Doc, _ Profile) []problem {
			var problems []problem
			for _, a := range []struct{ element, term, value string }{
				{"LineExtensionAmount", "BT-106", d.Totals.LineExtension},
				{"TaxExclusiveAmount", "BT-109", d.Totals.TaxExclusive},
				{"TaxInclusiveAmount", "BT-112", d.Totals.TaxInclusive},
				{"PayableAmount", "BT-115", d.Totals.Payable},
			} {
				loc := "/ubl:Invoice/cac:LegalMonetaryTotal/cbc:" + a.element
				if blank(a.value) {
					problems = append(problems, problem{fmt.Sprintf("%s (%s) is missing or empty", a.element, a.term), loc})
				} else if _, err := num.ParseDecimal(a.value); err != nil {
					problems = append(problems, problem{fmt.Sprintf("%s (%s): amount %q is not a decimal", a.element, a.term, a.value), loc})
				}
			}
			return problems
		})
}
