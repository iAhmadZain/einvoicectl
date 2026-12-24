package rules

import (
	"strings"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// The base document: net 100.00, VAT 15.00 at 15%, gross 115.00.
func TestArithmeticRules(t *testing.T) {
	sub := func(d *ubl.Doc) *ubl.TaxSubtotal { return &d.TaxTotals[0].Subtotals[0] }
	totals := func(d *ubl.Doc) *ubl.Totals { return &d.Totals }
	cases := []struct {
		id, name string
		edit     func(*ubl.Doc)
		status   Status
		want     string // in the finding message or skip reason
	}{
		{"EINV-CO-010", "ok", func(d *ubl.Doc) {}, Pass, ""},
		{"EINV-CO-010", "sum is rounded", func(d *ubl.Doc) { d.Lines[0].LineNet = "99.995" }, Pass, ""},
		{"EINV-CO-010", "total is not rounded", func(d *ubl.Doc) { totals(d).LineExtension = "99.999" }, Fail, "99.999"},
		{"EINV-CO-010", "one cent off", func(d *ubl.Doc) { totals(d).LineExtension = "100.01" }, Fail, "100.00"},
		{"EINV-CO-010", "unparsable line", func(d *ubl.Doc) { d.Lines[0].LineNet = "1,00" }, Fail, `"1,00" is not a decimal`},
		{"EINV-CO-010", "no lines", func(d *ubl.Doc) { d.Lines = nil }, Skipped, "cac:InvoiceLine"},
		{"EINV-CO-010", "line without amount", func(d *ubl.Doc) { d.Lines[0].LineNet = "" }, Skipped, "LineExtensionAmount"},

		{"EINV-CO-013", "ok without allowance or charge", func(d *ubl.Doc) {}, Pass, ""},
		{"EINV-CO-013", "allowance and charge", func(d *ubl.Doc) {
			totals(d).AllowanceTotal, totals(d).ChargeTotal, totals(d).TaxExclusive = "10.00", "5.00", "95.00"
		}, Pass, ""},
		{"EINV-CO-013", "allowance ignored", func(d *ubl.Doc) { totals(d).AllowanceTotal = "10.00" }, Fail, "90.00"},
		{"EINV-CO-013", "without either the comparison is exact", func(d *ubl.Doc) { totals(d).TaxExclusive = "100.001" }, Fail, "100.001"},
		{"EINV-CO-013", "no net", func(d *ubl.Doc) { totals(d).TaxExclusive = "" }, Skipped, "TaxExclusiveAmount"},

		{"EINV-CO-014", "ok", func(d *ubl.Doc) {}, Pass, ""},
		{"EINV-CO-014", "off", func(d *ubl.Doc) { sub(d).TaxAmount = "14.99" }, Fail, "14.99"},
		{"EINV-CO-014", "no breakdown", func(d *ubl.Doc) { d.TaxTotals[0].Subtotals = nil }, Skipped, "cac:TaxSubtotal"},
		{"EINV-CO-014", "no total in document currency", func(d *ubl.Doc) { d.TaxTotals = nil }, Skipped, "cac:TaxTotal"},

		{"EINV-CO-015", "ok", func(d *ubl.Doc) {}, Pass, ""},
		{"EINV-CO-015", "off", func(d *ubl.Doc) { totals(d).TaxInclusive = "115.01" }, Fail, "115.00"},
		{"EINV-CO-015", "two totals in the document currency", func(d *ubl.Doc) {
			d.TaxTotals = append(d.TaxTotals, ubl.TaxTotal{CurrencyID: "SAR", TaxAmount: "15.00"})
		}, Fail, "2 cac:TaxTotal"},
		{"EINV-CO-015", "tax currency total is not counted", func(d *ubl.Doc) {
			d.TaxTotals = append(d.TaxTotals, ubl.TaxTotal{CurrencyID: "USD", TaxAmount: "4.00"})
		}, Pass, ""},
		{"EINV-CO-015", "no VAT total", func(d *ubl.Doc) { d.TaxTotals = nil }, Skipped, "cbc:TaxAmount"},

		{"EINV-CO-016", "ok", func(d *ubl.Doc) {}, Pass, ""},
		{"EINV-CO-016", "prepaid", func(d *ubl.Doc) { totals(d).Prepaid, totals(d).Payable = "15.00", "100.00" }, Pass, ""},
		{"EINV-CO-016", "rounding", func(d *ubl.Doc) { totals(d).Rounding, totals(d).Payable = "-0.05", "114.95" }, Pass, ""},
		{"EINV-CO-016", "prepaid and rounding", func(d *ubl.Doc) {
			totals(d).Prepaid, totals(d).Rounding, totals(d).Payable = "15.00", "0.50", "100.50"
		}, Pass, ""},
		{"EINV-CO-016", "off", func(d *ubl.Doc) { totals(d).Payable = "115.01" }, Fail, "115.00"},
		{"EINV-CO-016", "without either the comparison is exact", func(d *ubl.Doc) { totals(d).Payable = "115.001" }, Fail, "115.001"},
		{"EINV-CO-016", "bad prepaid", func(d *ubl.Doc) { totals(d).Prepaid = "x" }, Fail, `"x" is not a decimal`},
		{"EINV-CO-016", "no payable", func(d *ubl.Doc) { totals(d).Payable = "" }, Skipped, "PayableAmount"},

		{"EINV-CO-017", "ok", func(d *ubl.Doc) {}, Pass, ""},
		{"EINV-CO-017", "0.99 above", func(d *ubl.Doc) { sub(d).TaxAmount = "15.99" }, Pass, ""},
		{"EINV-CO-017", "0.99 below", func(d *ubl.Doc) { sub(d).TaxAmount = "14.01" }, Pass, ""},
		{"EINV-CO-017", "1.00 above", func(d *ubl.Doc) { sub(d).TaxAmount = "16.00" }, Fail, "15.00"},
		{"EINV-CO-017", "1.00 below", func(d *ubl.Doc) { sub(d).TaxAmount = "14.00" }, Fail, "15.00"},
		{"EINV-CO-017", "signs are ignored", func(d *ubl.Doc) { sub(d).TaxAmount = "-15.00" }, Pass, ""},
		{"EINV-CO-017", "zero rate", func(d *ubl.Doc) { sub(d).Percent, sub(d).TaxAmount = "0", "0.49" }, Pass, ""},
		{"EINV-CO-017", "zero rate with tax", func(d *ubl.Doc) { sub(d).Percent, sub(d).TaxAmount = "0", "0.50" }, Fail, "0.50"},
		{"EINV-CO-017", "no rate, no tax", func(d *ubl.Doc) { sub(d).Percent, sub(d).TaxAmount = "", "0" }, Pass, ""},
		{"EINV-CO-017", "no rate with tax", func(d *ubl.Doc) { sub(d).Percent = "" }, Fail, "no VAT rate"},
		{"EINV-CO-017", "rate outside a VAT scheme does not count", func(d *ubl.Doc) { sub(d).TaxScheme = "OTH" }, Fail, "no VAT rate"},
		{"EINV-CO-017", "scheme is case-insensitive", func(d *ubl.Doc) { sub(d).TaxScheme = " vat " }, Pass, ""},
		{"EINV-CO-017", "no taxable amount", func(d *ubl.Doc) { sub(d).TaxableAmount = "" }, Skipped, "TaxableAmount"},
		{"EINV-CO-017", "no breakdown", func(d *ubl.Doc) { d.TaxTotals[0].Subtotals = nil }, Skipped, "cac:TaxSubtotal"},
	}
	for _, c := range cases {
		t.Run(c.id+" "+c.name, func(t *testing.T) {
			d := okDoc()
			c.edit(d)
			wantOutcome(t, check(t, c.id, d), c.status, c.want)
		})
	}
}

func wantOutcome(t *testing.T, o Outcome, status Status, want string) {
	t.Helper()
	text := o.SkipReason
	for _, f := range o.Findings {
		text += f.Message + "\n"
	}
	if o.Status != status || !strings.Contains(text, want) || (status == Pass && len(o.Findings) > 0) {
		t.Errorf("%+v, want %s containing %q", o, status, want)
	}
}
