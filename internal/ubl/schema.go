package ubl

import (
	"encoding/xml"
	"strings"
)

// node is one element the parser reads, at one position in the tree. Matching
// is by namespace and full ancestor path, never by local name alone.
type node struct {
	label    string // canonical prefixed name, for paths
	repeated bool
	children map[xml.Name]*node
	open     func(*builder)
	set      func(*builder, string, attrs)
	close    func(*builder) (duplicatePath string)
}

// builder holds the objects being filled.
type builder struct {
	doc   *Doc
	party *Party
	ac    *AllowanceCharge
	extra map[string]int // duplicates found on close, by path

	// cac:PartyTaxScheme and cac:AdditionalDocumentReference can only be
	// judged once they are complete.
	companyID, schemeID string
	refID               string
	refObject           *string
	qrSeen              bool
}

type attrs = map[xml.Name]string

func element(prefix, local string, children ...*node) *node {
	n := &node{label: prefix + ":" + local, children: map[xml.Name]*node{}}
	for _, c := range children {
		prefix, name, _ := strings.Cut(c.label, ":")
		ns := nsCBC
		if prefix == "cac" {
			ns = nsCAC
		}
		n.children[xml.Name{Space: ns, Local: name}] = c
	}
	return n
}

func cac(local string, children ...*node) *node { return element("cac", local, children...) }

// leaf is a cbc element whose text is stored.
func leaf(local string, set func(*builder, string)) *node {
	return leafAttr(local, func(b *builder, v string, _ attrs) { set(b, v) })
}

func leafAttr(local string, set func(*builder, string, attrs)) *node {
	n := element("cbc", local)
	n.set = set
	return n
}

// many marks a repeatable element. open may be nil.
func many(n *node, open func(*builder)) *node {
	n.repeated, n.open = true, open
	return n
}

func attr(a attrs, local string) string { return a[xml.Name{Local: local}] }

var schema = element("ubl", "Invoice",
	leaf("CustomizationID", func(b *builder, v string) { b.doc.CustomizationID = v }),
	leaf("ProfileID", func(b *builder, v string) { b.doc.ProfileID = v }),
	leaf("ID", func(b *builder, v string) { b.doc.ID = v }),
	leaf("UUID", func(b *builder, v string) { b.doc.UUID = v }),
	leaf("IssueDate", func(b *builder, v string) { b.doc.IssueDate = v }),
	leaf("IssueTime", func(b *builder, v string) { b.doc.IssueTime = v }),
	leafAttr("InvoiceTypeCode", func(b *builder, v string, a attrs) {
		b.doc.TypeCode, b.doc.TypeCodeName = v, attr(a, "name")
	}),
	leaf("DocumentCurrencyCode", func(b *builder, v string) { b.doc.Currency = v }),
	leaf("TaxCurrencyCode", func(b *builder, v string) { b.doc.TaxCurrency = v }),
	documentReference(),
	cac("AccountingSupplierParty", party("cac:AccountingSupplierParty", func(d *Doc) *Party { return &d.Supplier })),
	cac("AccountingCustomerParty", party("cac:AccountingCustomerParty", func(d *Doc) *Party { return &d.Customer })),
	allowanceCharge(func(b *builder) *[]AllowanceCharge { return &b.doc.DocAllowanceCharges }),
	taxTotal(),
	monetaryTotal(),
	invoiceLine(),
)

func documentReference() *node {
	ref := many(cac("AdditionalDocumentReference",
		leaf("ID", func(b *builder, v string) { b.refID = v }),
		cac("Attachment", leaf("EmbeddedDocumentBinaryObject", func(b *builder, v string) { b.refObject = &v })),
	), func(b *builder) { b.refID, b.refObject = "", nil })
	ref.close = func(b *builder) string {
		if b.refID != "QR" {
			return ""
		}
		if b.qrSeen {
			return "/ubl:Invoice/cac:AdditionalDocumentReference[cbc:ID='QR']"
		}
		b.qrSeen, b.doc.QR = true, b.refObject
		return ""
	}
	return ref
}

func party(label string, target func(*Doc) *Party) *node {
	taxScheme := many(cac("PartyTaxScheme",
		leaf("CompanyID", func(b *builder, v string) { b.companyID = v }),
		cac("TaxScheme", leaf("ID", func(b *builder, v string) { b.schemeID = v })),
	), func(b *builder) { b.companyID, b.schemeID = "", "" })
	// A party may hold a VAT registration and another tax registration. The
	// VAT one wins; otherwise the first is kept. Two VAT ones are ambiguous.
	taxScheme.close = func(b *builder) string {
		isVAT := strings.EqualFold(b.schemeID, "VAT")
		if strings.EqualFold(b.party.TaxSchemeID, "VAT") {
			if isVAT {
				return "/ubl:Invoice/" + label + "/cac:Party/cac:PartyTaxScheme[VAT]"
			}
			return ""
		}
		if isVAT || (b.party.CompanyID == "" && b.party.TaxSchemeID == "") {
			b.party.CompanyID, b.party.TaxSchemeID = b.companyID, b.schemeID
		}
		return ""
	}

	n := cac("Party",
		leaf("EndpointID", func(b *builder, v string) { b.party.EndpointID = v }),
		many(cac("PartyIdentification", leafAttr("ID", func(b *builder, v string, a attrs) {
			b.party.OtherIDs = append(b.party.OtherIDs, PartyID{ID: v, Scheme: attr(a, "schemeID")})
		})), nil),
		cac("PartyName", leaf("Name", func(b *builder, v string) { b.party.TradingName = v })),
		cac("PostalAddress",
			leaf("StreetName", func(b *builder, v string) { b.party.Street = v }),
			leaf("CityName", func(b *builder, v string) { b.party.City = v }),
			leaf("PostalZone", func(b *builder, v string) { b.party.PostalCode = v }),
			cac("Country", leaf("IdentificationCode", func(b *builder, v string) { b.party.Country = v })),
		),
		taxScheme,
		cac("PartyLegalEntity", leaf("RegistrationName", func(b *builder, v string) { b.party.RegistrationName = v })),
	)
	n.open = func(b *builder) { b.party = target(b.doc) }
	return n
}

func allowanceCharge(list func(*builder) *[]AllowanceCharge) *node {
	return many(cac("AllowanceCharge",
		leaf("ChargeIndicator", func(b *builder, v string) { b.ac.IsCharge = v == "true" || v == "1" }),
		leaf("Amount", func(b *builder, v string) { b.ac.Amount = v }),
		leaf("BaseAmount", func(b *builder, v string) { b.ac.BaseAmount = v }),
		leaf("MultiplierFactorNumeric", func(b *builder, v string) { b.ac.Percent = v }),
		leaf("AllowanceChargeReason", func(b *builder, v string) { b.ac.Reason = v }),
		cac("TaxCategory",
			leaf("ID", func(b *builder, v string) { b.ac.VATCategory = v }),
			leaf("Percent", func(b *builder, v string) { b.ac.VATPercent = v }),
		),
	), func(b *builder) {
		l := list(b)
		*l = append(*l, AllowanceCharge{})
		b.ac = &(*l)[len(*l)-1]
	})
}

func taxTotal() *node {
	current := func(b *builder) *TaxTotal { return &b.doc.TaxTotals[len(b.doc.TaxTotals)-1] }
	sub := func(b *builder) *TaxSubtotal {
		t := current(b)
		return &t.Subtotals[len(t.Subtotals)-1]
	}
	return many(cac("TaxTotal",
		leafAttr("TaxAmount", func(b *builder, v string, a attrs) {
			current(b).TaxAmount, current(b).CurrencyID = v, attr(a, "currencyID")
		}),
		many(cac("TaxSubtotal",
			leaf("TaxableAmount", func(b *builder, v string) { sub(b).TaxableAmount = v }),
			leaf("TaxAmount", func(b *builder, v string) { sub(b).TaxAmount = v }),
			cac("TaxCategory",
				leaf("ID", func(b *builder, v string) { sub(b).Category = v }),
				leaf("Percent", func(b *builder, v string) { sub(b).Percent = v }),
				leaf("TaxExemptionReasonCode", func(b *builder, v string) { sub(b).ExemptionCode = v }),
			),
		), func(b *builder) { current(b).Subtotals = append(current(b).Subtotals, TaxSubtotal{}) }),
	), func(b *builder) { b.doc.TaxTotals = append(b.doc.TaxTotals, TaxTotal{}) })
}

func monetaryTotal() *node {
	return cac("LegalMonetaryTotal",
		leaf("LineExtensionAmount", func(b *builder, v string) { b.doc.Totals.LineExtension = v }),
		leaf("TaxExclusiveAmount", func(b *builder, v string) { b.doc.Totals.TaxExclusive = v }),
		leaf("TaxInclusiveAmount", func(b *builder, v string) { b.doc.Totals.TaxInclusive = v }),
		leaf("AllowanceTotalAmount", func(b *builder, v string) { b.doc.Totals.AllowanceTotal = v }),
		leaf("ChargeTotalAmount", func(b *builder, v string) { b.doc.Totals.ChargeTotal = v }),
		leaf("PrepaidAmount", func(b *builder, v string) { b.doc.Totals.Prepaid = v }),
		leaf("PayableRoundingAmount", func(b *builder, v string) { b.doc.Totals.Rounding = v }),
		leaf("PayableAmount", func(b *builder, v string) { b.doc.Totals.Payable = v }),
	)
}

func invoiceLine() *node {
	line := func(b *builder) *Line { return &b.doc.Lines[len(b.doc.Lines)-1] }
	return many(cac("InvoiceLine",
		leaf("ID", func(b *builder, v string) { line(b).ID = v }),
		leafAttr("InvoicedQuantity", func(b *builder, v string, a attrs) {
			line(b).Quantity, line(b).UnitCode = v, attr(a, "unitCode")
		}),
		leaf("LineExtensionAmount", func(b *builder, v string) { line(b).LineNet = v }),
		allowanceCharge(func(b *builder) *[]AllowanceCharge { return &line(b).AllowanceCharges }),
		cac("Item",
			leaf("Name", func(b *builder, v string) { line(b).ItemName = v }),
			cac("ClassifiedTaxCategory",
				leaf("ID", func(b *builder, v string) { line(b).VATCategory = v }),
				leaf("Percent", func(b *builder, v string) { line(b).VATPercent = v }),
			),
		),
		cac("Price",
			leaf("PriceAmount", func(b *builder, v string) { line(b).Price = v }),
			leaf("BaseQuantity", func(b *builder, v string) { line(b).BaseQuantity = v }),
		),
	), func(b *builder) { b.doc.Lines = append(b.doc.Lines, Line{}) })
}
