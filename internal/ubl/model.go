// Package ubl holds the invoice model that rules are evaluated against, and the
// hardened parser that fills it. All values are strings, exactly as written
// apart from surrounding XML whitespace; rules decide what they mean.
package ubl

import (
	"regexp"
	"strings"
)

// PartyID is a party identifier and its schemeID.
type PartyID struct{ ID, Scheme string }

// Party is the seller or the buyer.
type Party struct {
	RegistrationName string    // cac:PartyLegalEntity/cbc:RegistrationName (BT-27 / BT-44)
	TradingName      string    // cac:PartyName/cbc:Name (not used by v0.1 rules)
	EndpointID       string    // cbc:EndpointID
	CompanyID        string    // cac:PartyTaxScheme/cbc:CompanyID (VAT id)
	TaxSchemeID      string    // cac:PartyTaxScheme/cac:TaxScheme/cbc:ID
	OtherIDs         []PartyID // cac:PartyIdentification/cbc:ID
	Street           string    // cac:PostalAddress/cbc:StreetName
	City             string    // cac:PostalAddress/cbc:CityName
	PostalCode       string    // cac:PostalAddress/cbc:PostalZone
	Country          string    // cac:PostalAddress/cac:Country/cbc:IdentificationCode
	HasPostalAddress bool      // cac:PostalAddress exists (BG-5 / BG-8)
}

// AllowanceCharge is a document-level or line-level allowance or charge.
type AllowanceCharge struct {
	IsCharge    bool   // cbc:ChargeIndicator
	Amount      string // cbc:Amount
	BaseAmount  string // cbc:BaseAmount
	Percent     string // cbc:MultiplierFactorNumeric
	VATCategory string // cac:TaxCategory/cbc:ID
	VATPercent  string // cac:TaxCategory/cbc:Percent
	Reason      string // cbc:AllowanceChargeReason
}

// TaxSubtotal is one VAT breakdown group.
type TaxSubtotal struct {
	TaxableAmount string // cbc:TaxableAmount
	TaxAmount     string // cbc:TaxAmount
	Category      string // cac:TaxCategory/cbc:ID
	Percent       string // cac:TaxCategory/cbc:Percent
	ExemptionCode string // cac:TaxCategory/cbc:TaxExemptionReasonCode
	TaxScheme     string // cac:TaxCategory/cac:TaxScheme/cbc:ID
}

// TaxTotal is one cac:TaxTotal.
type TaxTotal struct {
	CurrencyID string // cbc:TaxAmount/@currencyID
	TaxAmount  string // cbc:TaxAmount
	Subtotals  []TaxSubtotal
}

// Line is one cac:InvoiceLine.
type Line struct {
	ID               string // cbc:ID
	Quantity         string // cbc:InvoicedQuantity
	UnitCode         string // cbc:InvoicedQuantity/@unitCode
	BaseQuantity     string // cac:Price/cbc:BaseQuantity
	LineNet          string // cbc:LineExtensionAmount
	ItemName         string // cac:Item/cbc:Name
	VATCategory      string // cac:Item/cac:ClassifiedTaxCategory/cbc:ID
	VATPercent       string // cac:Item/cac:ClassifiedTaxCategory/cbc:Percent
	Price            string // cac:Price/cbc:PriceAmount
	AllowanceCharges []AllowanceCharge
}

// Totals is cac:LegalMonetaryTotal.
type Totals struct {
	LineExtension  string // BT-106
	TaxExclusive   string // BT-109
	TaxInclusive   string // BT-112
	AllowanceTotal string // BT-107
	ChargeTotal    string // BT-108
	Prepaid        string // BT-113
	Rounding       string // BT-114
	Payable        string // BT-115
}

// Doc is a parsed UBL 2.1 invoice.
type Doc struct {
	Raw                 []byte // exact input bytes: identification only
	RootNS              string
	Root                string
	CustomizationID     string
	ProfileID           string
	ID                  string // BT-1
	UUID                string
	IssueDate           string // BT-2
	IssueTime           string
	TypeCode            string // BT-3
	TypeCodeName        string // cbc:InvoiceTypeCode/@name
	Currency            string // BT-5
	TaxCurrency         string // BT-6
	Supplier            Party
	Customer            Party
	Totals              Totals
	DocAllowanceCharges []AllowanceCharge
	TaxTotals           []TaxTotal
	Lines               []Line
	QR                  *string // base64 text of the QR attachment, nil if absent

	Duplicates []DuplicateHit // singleton elements seen more than once
}

// DuplicateHit records a singleton element that appears more than once. Only
// the first occurrence is read.
type DuplicateHit struct {
	Path  string
	Count int
}

// InvoiceTaxTotal returns the TaxTotal holding BT-110: the first one in the
// document currency that has subtotals, else the first in the document
// currency.
func (d *Doc) InvoiceTaxTotal() (*TaxTotal, bool) {
	var first *TaxTotal
	for i := range d.TaxTotals {
		t := &d.TaxTotals[i]
		if d.Currency == "" || t.CurrencyID != d.Currency {
			continue
		}
		if len(t.Subtotals) > 0 {
			return t, true
		}
		if first == nil {
			first = t
		}
	}
	return first, first != nil
}

// transactionCode is the shape of @name under ZATCA (BR-KSA-06, "NNPNESB"): a
// subtype, 01 (tax) or 02 (simplified), followed by five flags.
var transactionCode = regexp.MustCompile(`^0[12][01]{5}$`)

// IsSimplified reports whether the invoice is a ZATCA simplified invoice. It is
// known only when TypeCodeName is a well-formed transaction code.
func (d *Doc) IsSimplified() (simplified, known bool) {
	if !transactionCode.MatchString(d.TypeCodeName) {
		return false, false
	}
	return strings.HasPrefix(d.TypeCodeName, "02"), true
}
