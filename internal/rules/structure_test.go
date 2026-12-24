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
		Root:      "Invoice",
		RootNS:    ubl.NamespaceInvoice,
		ID:        "INV-0001",
		IssueDate: "2026-01-15",
		TypeCode:  "388",
		Currency:  "SAR",
		Supplier:  ubl.Party{RegistrationName: "Example Trading Est."},
		Customer:  ubl.Party{RegistrationName: "Sample Buyer Co."},
		Totals:    ubl.Totals{LineExtension: "100.00", TaxExclusive: "100.00", TaxInclusive: "115.00", Payable: "115.00"},
	}
}

func check(t *testing.T, id string, d *ubl.Doc) Outcome {
	t.Helper()
	r, ok := Find(id)
	if !ok {
		t.Fatalf("%s is not in the catalog", id)
	}
	return r.Check(d)
}

func TestShippedRuleIDs(t *testing.T) {
	var got []string
	for _, r := range All() {
		got = append(got, r.ID)
	}
	want := []string{"EINV-S-001", "EINV-S-002", "EINV-S-003", "EINV-S-004", "EINV-S-005", "EINV-S-006", "EINV-S-007", "EINV-S-010"}
	if !slices.Equal(got, want) {
		t.Fatalf("catalog IDs %q, want %q", got, want)
	}
}

func TestShippedRulesPassOnOKDoc(t *testing.T) {
	for _, r := range All() {
		if o := r.Check(okDoc()); o.Status != Pass || len(o.Findings) != 0 {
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
		{"EINV-S-002", "50 characters", func(d *ubl.Doc) { d.ID = strings.Repeat("é", 50) }, nil},
		{"EINV-S-002", "51 characters", func(d *ubl.Doc) { d.ID = strings.Repeat("x", 51) }, []string{"51 characters"}},

		{"EINV-S-003", "missing", func(d *ubl.Doc) { d.IssueDate = "" }, []string{"missing or empty"}},
		{"EINV-S-003", "leap day", func(d *ubl.Doc) { d.IssueDate = "2028-02-29" }, nil},
		{"EINV-S-003", "not a real date", func(d *ubl.Doc) { d.IssueDate = "2026-02-29" }, []string{`"2026-02-29"`}},
		{"EINV-S-003", "other format", func(d *ubl.Doc) { d.IssueDate = "15/01/2026" }, []string{`"15/01/2026"`}},
		{"EINV-S-003", "short month", func(d *ubl.Doc) { d.IssueDate = "2026-1-15" }, []string{`"2026-1-15"`}},

		{"EINV-S-004", "missing", func(d *ubl.Doc) { d.TypeCode = "" }, []string{"missing or empty"}},
		{"EINV-S-004", "commercial invoice", func(d *ubl.Doc) { d.TypeCode = "380" }, nil},
		{"EINV-S-004", "credit note", func(d *ubl.Doc) { d.TypeCode = "381" }, nil},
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
