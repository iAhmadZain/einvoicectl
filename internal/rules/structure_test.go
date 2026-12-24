package rules

import (
	"slices"
	"strings"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// okDoc satisfies every structure rule.
func okDoc() *ubl.Doc {
	return &ubl.Doc{
		Root:         "Invoice",
		RootNS:       ubl.NamespaceInvoice,
		ID:           "INV-0001",
		UUID:         "00000000-0000-4000-8000-000000000001",
		IssueDate:    "2026-01-15",
		IssueTime:    "10:30:00",
		TypeCode:     "388",
		TypeCodeName: "0100000",
		Currency:     "SAR",
		Supplier: ubl.Party{RegistrationName: "Example Trading Est.", CompanyID: "300000000000003", TaxSchemeID: "VAT",
			HasPostalAddress: true, Country: "SA"},
		Customer: ubl.Party{RegistrationName: "Sample Buyer Co."},
		Totals:   ubl.Totals{LineExtension: "100.00", TaxExclusive: "100.00", TaxInclusive: "115.00", Payable: "115.00"},
		TaxTotals: []ubl.TaxTotal{{CurrencyID: "SAR", TaxAmount: "15.00", Subtotals: []ubl.TaxSubtotal{
			{TaxableAmount: "100.00", TaxAmount: "15.00", Category: "S", Percent: "15", TaxScheme: "VAT"}}}},
		Lines: []ubl.Line{{ID: "1", Quantity: "2", UnitCode: "PCE", LineNet: "100.00", ItemName: "Sample item"}},
	}
}

func check(t *testing.T, id string, d *ubl.Doc) Outcome {
	t.Helper()
	return checkAs(t, id, d, EN16931)
}

func checkAs(t *testing.T, id string, d *ubl.Doc, p Profile) Outcome {
	t.Helper()
	r, ok := Find(id)
	if !ok {
		t.Fatalf("%s is not in the catalog", id)
	}
	return r.Check(d, p)
}

func TestShippedRuleIDs(t *testing.T) {
	var got []string
	for _, r := range All() {
		got = append(got, r.ID)
	}
	want := []string{"EINV-S-001", "EINV-S-002", "EINV-S-003", "EINV-S-004", "EINV-S-005", "EINV-S-006", "EINV-S-007", "EINV-S-008", "EINV-S-009", "EINV-S-010", "EINV-S-011", "EINV-S-012", "EINV-S-013", "EINV-CO-010", "EINV-CO-013", "EINV-CO-014", "EINV-CO-015", "EINV-CO-016", "EINV-CO-017", "EINV-QR-001", "EINV-QR-002", "EINV-QR-003"}
	if !slices.Equal(got, want) {
		t.Fatalf("catalog IDs %q, want %q", got, want)
	}
}

func TestShippedRulesPassOnOKDoc(t *testing.T) {
	d := okDoc()
	d.QR = qrPayload(t, nil)
	for _, r := range All() {
		if o := r.Check(d, ZATCA); o.Status != Pass || len(o.Findings) != 0 {
			t.Errorf("%s: %+v", r.ID, o)
		}
	}
}

func TestStructureRules(t *testing.T) {
	cases := []struct {
		id, name string
		edit     func(*ubl.Doc)
		want     []string // substrings of the finding messages; nil means pass
	}{
		{"EINV-S-001", "other root", func(d *ubl.Doc) { d.Root = "Order" }, []string{"root element"}},
		{"EINV-S-001", "other namespace", func(d *ubl.Doc) { d.RootNS = "urn:x" }, []string{"root element"}},

		{"EINV-S-002", "missing", func(d *ubl.Doc) { d.ID = "" }, []string{"missing or empty"}},
		{"EINV-S-002", "blank", func(d *ubl.Doc) { d.ID = " \n" }, []string{"missing or empty"}},
		{"EINV-S-002", "long number (BR-02 sets no limit)", func(d *ubl.Doc) { d.ID = strings.Repeat("x", 500) }, nil},

		{"EINV-S-003", "missing", func(d *ubl.Doc) { d.IssueDate = "" }, []string{"missing or empty"}},
		{"EINV-S-003", "leap day", func(d *ubl.Doc) { d.IssueDate = "2028-02-29" }, nil},
		{"EINV-S-003", "not a real date", func(d *ubl.Doc) { d.IssueDate = "2026-02-29" }, []string{`"2026-02-29"`}},
		{"EINV-S-003", "other format", func(d *ubl.Doc) { d.IssueDate = "15/01/2026" }, []string{`"15/01/2026"`}},
		{"EINV-S-003", "short month", func(d *ubl.Doc) { d.IssueDate = "2026-1-15" }, []string{`"2026-1-15"`}},

		{"EINV-S-004", "missing", func(d *ubl.Doc) { d.TypeCode = "" }, []string{"missing or empty"}},
		{"EINV-S-004", "commercial invoice", func(d *ubl.Doc) { d.TypeCode = "380" }, nil},
		{"EINV-S-004", "credit note under en16931", func(d *ubl.Doc) { d.TypeCode = "381" },
			[]string{"381 is a credit-note type code; credit notes are out of scope in v0.1"}},
		{"EINV-S-004", "name is not checked under en16931", func(d *ubl.Doc) { d.TypeCodeName = "x" }, nil},
		{"EINV-S-004", "debit note", func(d *ubl.Doc) { d.TypeCode = "383" }, nil},
		{"EINV-S-004", "unknown", func(d *ubl.Doc) { d.TypeCode = "999" }, []string{`"999"`}},
		{"EINV-S-004", "two codes", func(d *ubl.Doc) { d.TypeCode = "380 381" }, []string{`"380 381"`}},

		{"EINV-S-005", "missing", func(d *ubl.Doc) { d.Currency = "" }, []string{"missing or empty"}},
		{"EINV-S-005", "lower case", func(d *ubl.Doc) { d.Currency = "sar" }, []string{`"sar"`}},
		{"EINV-S-005", "unknown", func(d *ubl.Doc) { d.Currency = "ABC" }, []string{`"ABC"`}},

		{"EINV-S-006", "missing", func(d *ubl.Doc) { d.Supplier = ubl.Party{TradingName: "Example Shop"} }, []string{"seller"}},
		{"EINV-S-007", "missing", func(d *ubl.Doc) { d.Customer = ubl.Party{TradingName: "Example Shop"} }, []string{"buyer"}},

		{"EINV-S-010", "no totals", func(d *ubl.Doc) { d.Totals = ubl.Totals{} },
			[]string{"LineExtensionAmount", "TaxExclusiveAmount", "TaxInclusiveAmount", "PayableAmount"}},
		{"EINV-S-010", "one missing", func(d *ubl.Doc) { d.Totals.Payable = "" }, []string{"PayableAmount (BT-115) is missing"}},
		{"EINV-S-010", "unparsable", func(d *ubl.Doc) { d.Totals.TaxInclusive = "1,000.00" }, []string{`amount "1,000.00" is not a decimal`}},
		{"EINV-S-010", "negative", func(d *ubl.Doc) { d.Totals.Payable = "-1.00" }, nil},

		{"EINV-S-008", "no address", func(d *ubl.Doc) { d.Supplier.HasPostalAddress, d.Supplier.Country = false, "" }, []string{"postal address (BG-5) is missing"}},
		{"EINV-S-008", "no country", func(d *ubl.Doc) { d.Supplier.Country = "" }, []string{"country code (BT-40) is missing"}},
		{"EINV-S-008", "three letters", func(d *ubl.Doc) { d.Supplier.Country = "SAU" }, []string{`"SAU"`}},
		{"EINV-S-008", "lower case", func(d *ubl.Doc) { d.Supplier.Country = "sa" }, []string{`"sa"`}},
		{"EINV-S-008", "street, city and postcode are not required by BR-08", func(d *ubl.Doc) { d.Supplier.Street = "" }, nil},

		{"EINV-S-009", "no lines", func(d *ubl.Doc) { d.Lines = nil }, []string{"at least one invoice line"}},
		{"EINV-S-009", "empty line", func(d *ubl.Doc) { d.Lines = []ubl.Line{{}} }, []string{"BT-126", "BT-129", "BT-130", "BT-131", "BT-153"}},
		{"EINV-S-009", "second line", func(d *ubl.Doc) { d.Lines = append(d.Lines, d.Lines[0]); d.Lines[1].UnitCode = "" }, []string{"BT-130"}},
		{"EINV-S-009", "unparsable quantity", func(d *ubl.Doc) { d.Lines[0].Quantity = "two" }, []string{`"two" is not a decimal`}},
		{"EINV-S-009", "unparsable net amount", func(d *ubl.Doc) { d.Lines[0].LineNet = "1,00" }, []string{`"1,00" is not a decimal`}},

		{"EINV-S-011", "no tax total", func(d *ubl.Doc) { d.TaxTotals = nil }, []string{"BG-23", "BT-110"}},
		{"EINV-S-011", "no breakdown", func(d *ubl.Doc) { d.TaxTotals[0].Subtotals = nil }, []string{"BG-23"}},
		{"EINV-S-011", "other currency only", func(d *ubl.Doc) { d.TaxTotals[0].CurrencyID = "USD" }, []string{"BT-110"}},
		{"EINV-S-011", "unparsable total", func(d *ubl.Doc) { d.TaxTotals[0].TaxAmount = "x" }, []string{`"x" is not a decimal`}},
		{"EINV-S-011", "empty total", func(d *ubl.Doc) { d.TaxTotals[0].TaxAmount = "" }, []string{"BT-110) is missing"}},
	}
	for _, c := range cases {
		t.Run(c.id+" "+c.name, func(t *testing.T) {
			d := okDoc()
			c.edit(d)
			o := check(t, c.id, d)
			if c.want == nil {
				if o.Status != Pass || len(o.Findings) != 0 {
					t.Fatalf("%+v, want pass", o)
				}
				return
			}
			if o.Status != Fail || len(o.Findings) != len(c.want) {
				t.Fatalf("%+v, want %d findings", o, len(c.want))
			}
			for i, f := range o.Findings {
				if f.RuleID != c.id || f.Severity != SeverityError || !strings.HasPrefix(f.Location, "/ubl:Invoice") || !strings.Contains(f.Message, c.want[i]) {
					t.Errorf("finding %+v, want message containing %q", f, c.want[i])
				}
			}
		})
	}
}

func TestTypeCodeUnderZATCA(t *testing.T) {
	for _, c := range []struct {
		code, name string
		want       Status
	}{
		{"381", "0100000", Pass},
		{"381", "", Pass},
		{"388", "0200000", Pass},
		{"388", "0111111", Pass},
		{"388", "0300000", Fail}, // subtype is 01 or 02
		{"388", "010000", Fail},  // six positions
		{"388", "0100002", Fail}, // flags are 0 or 1
		{"999", "0100000", Fail},
	} {
		d := okDoc()
		d.TypeCode, d.TypeCodeName = c.code, c.name
		if o := checkAs(t, "EINV-S-004", d, ZATCA); o.Status != c.want {
			t.Errorf("%s name %q: %+v, want %s", c.code, c.name, o, c.want)
		}
	}
}

func TestZATCAStructureRules(t *testing.T) {
	cases := []struct {
		id, name string
		edit     func(*ubl.Doc)
		want     string // empty means pass
	}{
		{"EINV-S-012", "ok", func(d *ubl.Doc) {}, ""},
		{"EINV-S-012", "lower-case scheme", func(d *ubl.Doc) { d.Supplier.TaxSchemeID = "vat" }, ""},
		{"EINV-S-012", "missing", func(d *ubl.Doc) { d.Supplier.CompanyID = "" }, "missing"},
		{"EINV-S-012", "other scheme", func(d *ubl.Doc) { d.Supplier.TaxSchemeID = "OTH" }, "TaxScheme"},
		{"EINV-S-012", "14 digits", func(d *ubl.Doc) { d.Supplier.CompanyID = "30000000000003" }, "15 digits"},
		{"EINV-S-012", "wrong first digit", func(d *ubl.Doc) { d.Supplier.CompanyID = "100000000000003" }, "15 digits"},
		{"EINV-S-012", "wrong last digit", func(d *ubl.Doc) { d.Supplier.CompanyID = "300000000000001" }, "15 digits"},
		{"EINV-S-012", "letters", func(d *ubl.Doc) { d.Supplier.CompanyID = "3000000000000A3" }, "15 digits"},
		{"EINV-S-013", "ok", func(d *ubl.Doc) {}, ""},
		{"EINV-S-013", "BR-KSA-03 fixes no group lengths", func(d *ubl.Doc) { d.UUID = "abc-123" }, ""},
		{"EINV-S-013", "missing", func(d *ubl.Doc) { d.UUID = "" }, "missing"},
		{"EINV-S-013", "braces", func(d *ubl.Doc) { d.UUID = "{abc}" }, "letters, digits and dashes"},
		{"EINV-S-013", "space", func(d *ubl.Doc) { d.UUID = "a b" }, "letters, digits and dashes"},
	}
	for _, c := range cases {
		d := okDoc()
		c.edit(d)
		o := checkAs(t, c.id, d, ZATCA)
		if c.want == "" {
			if o.Status != Pass {
				t.Errorf("%s %s: %+v", c.id, c.name, o)
			}
		} else if o.Status != Fail || len(o.Findings) != 1 || !strings.Contains(o.Findings[0].Message, c.want) {
			t.Errorf("%s %s: %+v, want %q", c.id, c.name, o, c.want)
		}
	}
	for _, id := range []string{"EINV-S-012", "EINV-S-013"} {
		if r, _ := Find(id); !slices.Equal(r.Profiles, []Profile{ZATCA}) {
			t.Errorf("%s profiles %v", id, r.Profiles)
		}
	}
}
