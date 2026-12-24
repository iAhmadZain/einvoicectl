package rules

import (
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// The cases here come from the differential check against the ZATCA SDK
// (docs/differential.md).

// ZATCA invoices carry a second cac:TaxTotal without subtotals, for the VAT
// total in the tax accounting currency (BR-KSA-EN16931-09). When that currency
// is the invoice currency there are two amounts in it.
func TestCO015UnderZATCAFollowsTheSDKFormula(t *testing.T) {
	second := func(d *ubl.Doc) {
		d.TaxTotals = append([]ubl.TaxTotal{{CurrencyID: "SAR", TaxAmount: "15.00"}}, d.TaxTotals...)
	}
	cases := []struct {
		name    string
		profile Profile
		edit    func(*ubl.Doc)
		status  Status
		want    string
	}{
		{"zatca, second total without subtotals", ZATCA, second, Pass, ""},
		{"en16931 wants exactly one", EN16931, second, Fail, "2 cac:TaxTotal amounts"},
		{"zatca sums the subtotals, not BT-110", ZATCA,
			func(d *ubl.Doc) { d.TaxTotals[0].TaxAmount = "99.00" }, Pass, ""},
		{"zatca wrong total", ZATCA,
			func(d *ubl.Doc) { second(d); d.Totals.TaxInclusive = "116.00" }, Fail, "is 116.00 but should be 115.00"},
		{"zatca two totals with subtotals", ZATCA,
			func(d *ubl.Doc) { d.TaxTotals = append(d.TaxTotals, d.TaxTotals[0]) }, Fail, "should be 130.00"},
		{"zatca no subtotals", ZATCA,
			func(d *ubl.Doc) { d.TaxTotals[0].Subtotals = nil }, Skipped, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := okDoc()
			c.edit(d)
			wantOutcome(t, checkAs(t, "EINV-CO-015", d, c.profile), c.status, c.want)
		})
	}
}

// BR-KSA-42, BR-KSA-25 and BR-KSA-71.
func TestBuyerNameOnSimplifiedInvoices(t *testing.T) {
	cases := []struct {
		name, code, exemption string
		profile               Profile
		status                Status
	}{
		{"standard", "0100000", "", ZATCA, Fail},
		{"simplified", "0200000", "", ZATCA, Pass},
		{"simplified summary", "0200010", "", ZATCA, Fail},
		{"simplified, education", "0200000", "VATEX-SA-EDU", ZATCA, Fail},
		{"simplified, health", "0200000", "VATEX-SA-HEA", ZATCA, Fail},
		{"subtype unknown", "", "", ZATCA, Fail},
		{"en16931 always wants it", "0200000", "", EN16931, Fail},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := okDoc()
			d.Customer.RegistrationName = ""
			d.TypeCodeName = c.code
			d.TaxTotals[0].Subtotals[0].ExemptionCode = c.exemption
			if o := checkAs(t, "EINV-S-007", d, c.profile); o.Status != c.status {
				t.Errorf("got %+v, want %s", o, c.status)
			}
		})
	}
}

// Fatoora issues the QR code of a standard invoice at clearance and the SDK
// does not validate one, so what is wrong with it is only a warning.
func TestQRProblemsOnStandardInvoicesAreWarnings(t *testing.T) {
	for name, c := range map[string]struct {
		code string
		want Severity
	}{
		"standard":        {"0100000", SeverityWarning},
		"simplified":      {"0200000", SeverityError},
		"subtype unknown": {"", SeverityError},
	} {
		d := okDoc()
		d.TypeCodeName = c.code
		for id, qr := range map[string]*string{
			"EINV-QR-001": qrPayload(t, map[int]string{2: "123"}),
			"EINV-QR-002": qrPayload(t, map[int]string{4: "1.00"}),
		} {
			d.QR = qr
			o := checkAs(t, id, d, ZATCA)
			if o.Status != Fail || len(o.Findings) != 1 || o.Findings[0].Severity != c.want {
				t.Errorf("%s %s: got %+v, want one %s", name, id, o, c.want)
			}
		}
	}
}
