package rules

import (
	"fmt"
	"regexp"
	"slices"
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
			if _, known := d.IsSimplified(); p == ZATCA && d.TypeCodeName != "" && !known {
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
		"The buyer's registered name belongs in cac:PartyLegalEntity/cbc:RegistrationName. cac:PartyName does not satisfy this. Under the zatca profile a simplified invoice needs it only if it is a summary invoice or has an education or health exemption (VATEX-SA-EDU, VATEX-SA-HEA).",
		func(d *ubl.Doc, p Profile) []problem {
			if blank(d.Customer.RegistrationName) && (p != ZATCA || buyerNameRequired(d)) {
				return one("/ubl:Invoice/cac:AccountingCustomerParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName",
					"buyer name (BT-44) is missing or empty")
			}
			return nil
		})
}

// buyerNameRequired follows BR-KSA-42, BR-KSA-25 and BR-KSA-71 (XML
// Implementation Standard v1.2). ZATCA's copy of the EN 16931 rules has no
// BR-07. An invoice of unknown subtype is held to BR-07.
func buyerNameRequired(d *ubl.Doc) bool {
	if simplified, known := d.IsSimplified(); !known || !simplified {
		return true
	}
	if d.TypeCodeName[5] == '1' { // NNPNESB: S, summary invoice
		return true
	}
	for _, t := range d.TaxTotals {
		for _, s := range t.Subtotals {
			if s.ExemptionCode == "VATEX-SA-EDU" || s.ExemptionCode == "VATEX-SA-HEA" {
				return true
			}
		}
	}
	return false
}

const supplierParty = "/ubl:Invoice/cac:AccountingSupplierParty/cac:Party"

func ruleS008() Rule {
	return structureRule("EINV-S-008", "Seller postal address and country code are present",
		"EN16931 BR-08, BR-09, BR-CL-14 "+artefacts,
		"The seller needs cac:PostalAddress with cac:Country/cbc:IdentificationCode. Use the two-letter ISO 3166-1 code such as SA or DE.",
		func(d *ubl.Doc, _ Profile) []problem {
			const address = supplierParty + "/cac:PostalAddress"
			const loc = address + "/cac:Country/cbc:IdentificationCode"
			switch {
			case !d.Supplier.HasPostalAddress:
				return one(address, "seller postal address (BG-5) is missing")
			case blank(d.Supplier.Country):
				return one(loc, "seller country code (BT-40) is missing or empty")
			case !countryCodes[d.Supplier.Country]:
				return one(loc, "seller country code (BT-40) %q is not an ISO 3166-1 alpha-2 code", d.Supplier.Country)
			}
			return nil
		})
}

func ruleS009() Rule {
	return structureRule("EINV-S-009", "Every invoice line has its required fields",
		"EN16931 BR-16, BR-21, BR-22, BR-23, BR-24, BR-25 "+artefacts,
		"An invoice needs at least one cac:InvoiceLine, and each line needs cbc:ID, cbc:InvoicedQuantity with a unitCode, cbc:LineExtensionAmount and cac:Item/cbc:Name. Quantities and amounts are plain decimals.",
		func(d *ubl.Doc, _ Profile) []problem {
			if len(d.Lines) == 0 {
				return one("/ubl:Invoice/cac:InvoiceLine", "an invoice needs at least one invoice line (BG-25)")
			}
			var problems []problem
			for i, l := range d.Lines {
				line := lineLocation(i)
				add := func(element, format string, args ...any) {
					problems = append(problems, one(line+element, format, args...)...)
				}
				if blank(l.ID) {
					add("/cbc:ID", "line identifier (BT-126) is missing or empty")
				}
				if blank(l.Quantity) {
					add("/cbc:InvoicedQuantity", "invoiced quantity (BT-129) is missing or empty")
				} else if _, err := num.ParseDecimal(l.Quantity); err != nil {
					add("/cbc:InvoicedQuantity", "invoiced quantity (BT-129) %q is not a decimal", l.Quantity)
				}
				if blank(l.UnitCode) {
					add("/cbc:InvoicedQuantity/@unitCode", "quantity unit of measure code (BT-130) is missing or empty")
				}
				if blank(l.LineNet) {
					add("/cbc:LineExtensionAmount", "line net amount (BT-131) is missing or empty")
				} else if _, err := num.ParseDecimal(l.LineNet); err != nil {
					add("/cbc:LineExtensionAmount", "line net amount (BT-131) %q is not a decimal", l.LineNet)
				}
				if blank(l.ItemName) {
					add("/cac:Item/cbc:Name", "item name (BT-153) is missing or empty")
				}
			}
			return problems
		})
}

// lineLocation is the path of the line at index i.
func lineLocation(i int) string { return fmt.Sprintf("/ubl:Invoice/cac:InvoiceLine[%d]", i+1) }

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

func ruleS011() Rule {
	return structureRule("EINV-S-011", "VAT breakdown and VAT total are present",
		"EN16931 BR-CO-18 "+artefacts+"; BT-110",
		"cac:TaxTotal needs at least one cac:TaxSubtotal, and the invoice VAT total must be a cbc:TaxAmount whose currencyID is the document currency.",
		func(d *ubl.Doc, _ Profile) []problem {
			const loc = "/ubl:Invoice/cac:TaxTotal"
			var problems []problem
			if !slices.ContainsFunc(d.TaxTotals, func(t ubl.TaxTotal) bool { return len(t.Subtotals) > 0 }) {
				problems = one(loc+"/cac:TaxSubtotal", "no VAT breakdown group (BG-23)")
			}
			switch t, ok := d.InvoiceTaxTotal(); {
			case !ok:
				problems = append(problems, one(loc, "no VAT total (BT-110) in the document currency")...)
			case blank(t.TaxAmount):
				problems = append(problems, one(loc+"/cbc:TaxAmount", "VAT total (BT-110) is missing or empty")...)
			default:
				if _, err := num.ParseDecimal(t.TaxAmount); err != nil {
					problems = append(problems, one(loc+"/cbc:TaxAmount", "VAT total (BT-110) %q is not a decimal", t.TaxAmount)...)
				}
			}
			return problems
		})
}

// zatcaOnly limits a rule to the zatca profile.
func zatcaOnly(r Rule) Rule {
	r.Profiles = []Profile{ZATCA}
	return r
}

var vatNumber = regexp.MustCompile(`^3\d{13}3$`)

func ruleS012() Rule {
	return zatcaOnly(structureRule("EINV-S-012", "Seller VAT number has the ZATCA shape",
		"ZATCA XML Implementation Standard v1.2 BR-KSA-39, BR-KSA-40",
		"The seller's VAT or group VAT number belongs in cac:PartyTaxScheme/cbc:CompanyID with cac:TaxScheme/cbc:ID VAT. It has 15 digits and starts and ends with 3.",
		func(d *ubl.Doc, _ Profile) []problem {
			const loc = supplierParty + "/cac:PartyTaxScheme"
			switch s := d.Supplier; {
			case blank(s.CompanyID):
				return one(loc+"/cbc:CompanyID", "seller VAT registration number (BT-31) is missing or empty")
			case !strings.EqualFold(s.TaxSchemeID, "VAT"):
				return one(loc+"/cac:TaxScheme/cbc:ID", "seller tax registration has TaxScheme %q, want VAT", s.TaxSchemeID)
			case !vatNumber.MatchString(s.CompanyID):
				return one(loc+"/cbc:CompanyID", "seller VAT number %q is not 15 digits starting and ending with 3", s.CompanyID)
			}
			return nil
		}))
}

var uuidCharacters = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

func ruleS013() Rule {
	return zatcaOnly(structureRule("EINV-S-013", "Invoice UUID is present",
		"ZATCA XML Implementation Standard v1.2 BR-KSA-03",
		"cbc:UUID identifies the document for ZATCA. Set a unique value made of letters, digits and dashes.",
		func(d *ubl.Doc, _ Profile) []problem {
			const loc = "/ubl:Invoice/cbc:UUID"
			switch {
			case blank(d.UUID):
				return one(loc, "UUID (KSA-1) is missing or empty")
			case !uuidCharacters.MatchString(d.UUID):
				return one(loc, "UUID (KSA-1) %q has characters other than letters, digits and dashes", d.UUID)
			}
			return nil
		}))
}
