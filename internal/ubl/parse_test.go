package ubl

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	invoiceOpen = `<Invoice xmlns="` + nsInvoice + `" xmlns:cac="` + nsCAC + `" xmlns:cbc="` + nsCBC + `">`
	invoiceEnd  = `</Invoice>`
)

func invoice(inner string) []byte { return []byte(invoiceOpen + inner + invoiceEnd) }

func fixture(t *testing.T, name string) (*Doc, error) {
	t.Helper()
	return ParseFile(filepath.Join("testdata", name))
}

func mustParse(t *testing.T, b []byte) *Doc {
	t.Helper()
	d, err := Parse(b)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return d
}

func TestParseFullInvoice(t *testing.T) {
	got, err := fixture(t, "minimal_default_ns.xml")
	if err != nil {
		t.Fatal(err)
	}
	qr := "c3ludGhldGlj"
	want := &Doc{
		Raw:             got.Raw,
		RootNS:          nsInvoice,
		Root:            "Invoice",
		CustomizationID: "urn:cen.eu:en16931:2017",
		ProfileID:       "reporting:1.0",
		ID:              "INV-0001",
		UUID:            "00000000-0000-4000-8000-000000000001",
		IssueDate:       "2026-01-15",
		IssueTime:       "10:30:00",
		TypeCode:        "388",
		TypeCodeName:    "0100000",
		Currency:        "SAR",
		TaxCurrency:     "SAR",
		Supplier: Party{
			RegistrationName: "Example Trading Est.",
			TradingName:      "Example Shop",
			EndpointID:       "seller@example.com",
			CompanyID:        "300000000000003",
			TaxSchemeID:      "VAT",
			OtherIDs:         []PartyID{{ID: "0000000000", Scheme: "CRN"}},
			Street:           "Example Street",
			City:             "Example City",
			PostalCode:       "00000",
			Country:          "SA",
			HasPostalAddress: true,
		},
		Customer: Party{RegistrationName: "Sample Buyer Co."},
		Totals: Totals{
			LineExtension: "100.00", TaxExclusive: "90.00", TaxInclusive: "103.50",
			AllowanceTotal: "10.00", ChargeTotal: "0.00", Prepaid: "0.00",
			Rounding: "0.00", Payable: "103.50",
		},
		DocAllowanceCharges: []AllowanceCharge{{
			Amount: "10.00", BaseAmount: "100.00", Percent: "10",
			VATCategory: "S", VATPercent: "15", Reason: "Sample discount",
		}},
		TaxTotals: []TaxTotal{
			{CurrencyID: "SAR", TaxAmount: "13.50"},
			{CurrencyID: "SAR", TaxAmount: "13.50", Subtotals: []TaxSubtotal{
				{TaxableAmount: "90.00", TaxAmount: "13.50", Category: "S", Percent: "15"},
			}},
		},
		Lines: []Line{{
			ID: "1", Quantity: "2", UnitCode: "PCE", BaseQuantity: "1", LineNet: "100.00",
			ItemName: "Sample item", VATCategory: "S", VATPercent: "15", Price: "50.00",
		}},
		QR: &qr,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestPrefixesDoNotMatter(t *testing.T) {
	a, err := fixture(t, "minimal_default_ns.xml")
	if err != nil {
		t.Fatal(err)
	}
	b, err := fixture(t, "prefixed.xml")
	if err != nil {
		t.Fatal(err)
	}
	a.Raw, b.Raw = nil, nil
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("default  %+v\nprefixed %+v", a, b)
	}
}

func TestFixtureErrors(t *testing.T) {
	cases := []struct {
		file string
		want error
		text string
	}{
		{"creditnote.xml", ErrUnsupported, "Invoice root with a type code"},
		{"utf16.xml", ErrUnsupported, "UTF-16 input is not supported; convert to UTF-8"},
		{"doctype.xml", ErrDirective, ""},
		{"two_roots.xml", ErrTrailingData, ""},
		{"trailing_garbage.xml", ErrTrailingData, ""},
		{"undeclared_prefix.xml", ErrUnsupported, `undeclared namespace prefix "x"`},
		{"depth_65.xml", ErrTooDeep, ""},
		{"not_xml.txt", ErrNotXML, ""},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			d, err := fixture(t, c.file)
			if d != nil || !errors.Is(err, c.want) || !strings.Contains(err.Error(), c.text) {
				t.Fatalf("doc %v, err %v; want %v containing %q", d, err, c.want, c.text)
			}
		})
	}
}

func TestWrongPartyNameLeavesRegistrationNameEmpty(t *testing.T) {
	d, err := fixture(t, "wrong_party_name.xml")
	if err != nil {
		t.Fatal(err)
	}
	if d.Supplier.RegistrationName != "" || d.Customer.RegistrationName != "" {
		t.Fatalf("RegistrationName filled from PartyName: %+v %+v", d.Supplier, d.Customer)
	}
	if d.Supplier.TradingName != "Example Trading Est." || d.Customer.TradingName != "Sample Buyer Co." {
		t.Fatalf("TradingName: %+v %+v", d.Supplier, d.Customer)
	}
}

func TestDuplicateSingletonKeepsFirst(t *testing.T) {
	d, err := fixture(t, "duplicate_id.xml")
	if err != nil {
		t.Fatal(err)
	}
	want := []DuplicateHit{{Path: "/ubl:Invoice/cbc:ID", Count: 2}}
	if d.ID != "FIRST" || !reflect.DeepEqual(d.Duplicates, want) {
		t.Fatalf("ID %q, Duplicates %+v", d.ID, d.Duplicates)
	}
}

func TestDuplicateSubtreeIsIgnored(t *testing.T) {
	// A second aggregate must not fill the gaps of the first.
	d := mustParse(t, invoice(`
		<cac:LegalMonetaryTotal><cbc:PayableAmount>1.00</cbc:PayableAmount></cac:LegalMonetaryTotal>
		<cac:LegalMonetaryTotal><cbc:PayableAmount>2.00</cbc:PayableAmount><cbc:TaxInclusiveAmount>2.00</cbc:TaxInclusiveAmount></cac:LegalMonetaryTotal>
		<cac:LegalMonetaryTotal/>
		<cac:InvoiceLine><cbc:ID>1</cbc:ID></cac:InvoiceLine>
		<cac:InvoiceLine><cbc:ID>2</cbc:ID><cbc:ID>3</cbc:ID></cac:InvoiceLine>`))
	want := []DuplicateHit{
		{Path: "/ubl:Invoice/cac:LegalMonetaryTotal", Count: 3},
		{Path: "/ubl:Invoice/cac:InvoiceLine[2]/cbc:ID", Count: 2},
	}
	if d.Totals != (Totals{Payable: "1.00"}) || !reflect.DeepEqual(d.Duplicates, want) {
		t.Fatalf("Totals %+v, Duplicates %+v", d.Totals, d.Duplicates)
	}
	if len(d.Lines) != 2 || d.Lines[1].ID != "2" {
		t.Fatalf("Lines %+v", d.Lines)
	}
}

func TestPartyTaxSchemePrefersVAT(t *testing.T) {
	scheme := func(id, sch string) string {
		return `<cac:PartyTaxScheme><cbc:CompanyID>` + id + `</cbc:CompanyID><cac:TaxScheme><cbc:ID>` + sch + `</cbc:ID></cac:TaxScheme></cac:PartyTaxScheme>`
	}
	party := func(inner string) []byte {
		return invoice(`<cac:AccountingSupplierParty><cac:Party>` + inner + `</cac:Party></cac:AccountingSupplierParty>`)
	}
	d := mustParse(t, party(scheme("LOCAL-1", "OTH")+scheme("300000000000003", "VAT")))
	if d.Supplier.CompanyID != "300000000000003" || d.Supplier.TaxSchemeID != "VAT" || len(d.Duplicates) != 0 {
		t.Fatalf("%+v %+v", d.Supplier, d.Duplicates)
	}
	d = mustParse(t, party(scheme("300000000000003", "VAT")+scheme("399999999999993", "VAT")))
	if d.Supplier.CompanyID != "300000000000003" || len(d.Duplicates) != 0 {
		t.Fatalf("%+v %+v", d.Supplier, d.Duplicates)
	}
}

func TestSecondQRReferenceIsADuplicate(t *testing.T) {
	ref := func(v string) string {
		return `<cac:AdditionalDocumentReference><cbc:ID>QR</cbc:ID><cac:Attachment><cbc:EmbeddedDocumentBinaryObject>` + v +
			`</cbc:EmbeddedDocumentBinaryObject></cac:Attachment></cac:AdditionalDocumentReference>`
	}
	d := mustParse(t, invoice(ref("first")+ref("second")))
	if d.QR == nil || *d.QR != "first" || len(d.Duplicates) != 1 || d.Duplicates[0].Count != 2 {
		t.Fatalf("QR %v, Duplicates %+v", d.QR, d.Duplicates)
	}
}

func TestNestedIDIsNotTheInvoiceID(t *testing.T) {
	d, err := fixture(t, "nested_id.xml")
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "" || len(d.Lines) != 1 || d.Lines[0].ID != "LINE-1" {
		t.Fatalf("ID %q, Lines %+v", d.ID, d.Lines)
	}
}

func TestFieldsNeedTheRightNamespace(t *testing.T) {
	d := mustParse(t, invoice(`<ID>a</ID><cac:ID>b</cac:ID><o:ID xmlns:o="urn:other">c</o:ID>`))
	if d.ID != "" || len(d.Duplicates) != 0 {
		t.Fatalf("ID %q, Duplicates %+v", d.ID, d.Duplicates)
	}
}

func TestNumbersAreNotParsed(t *testing.T) {
	d := mustParse(t, invoice("<cac:LegalMonetaryTotal><cbc:PayableAmount>\n  1,000.00 <!-- c -->x\n</cbc:PayableAmount></cac:LegalMonetaryTotal>"))
	if d.Totals.Payable != "1,000.00 x" {
		t.Fatalf("Payable %q", d.Totals.Payable)
	}
}

func TestParseKeepsRawAndStripsBOM(t *testing.T) {
	in := append([]byte{0xEF, 0xBB, 0xBF}, invoice(`<cbc:ID>1</cbc:ID>`)...)
	d := mustParse(t, in)
	if d.ID != "1" || !bytes.Equal(d.Raw, in) {
		t.Fatalf("ID %q, raw %d bytes, want %d", d.ID, len(d.Raw), len(in))
	}
}

func TestParseRejects(t *testing.T) {
	root := `<Invoice xmlns="` + nsInvoice + `"`
	cases := []struct {
		name string
		in   string
		want error
	}{
		{"empty", "", ErrNotXML},
		{"only a comment", "<!-- x -->", ErrNotXML},
		{"unclosed", root + ">", ErrNotXML},
		{"mismatched end", root + "><a></b></Invoice>", ErrNotXML},
		{"stray end", root + "/></a>", ErrTrailingData},
		{"junk markup after root", root + "/><<<", ErrTrailingData},
		{"text before root", "x" + root + "/>", ErrNotXML},
		{"late declaration", " <?xml version=\"1.0\"?>" + root + "/>", ErrNotXML},
		{"duplicate attribute", root + ` a="1" a="2"/>`, ErrNotXML},
		{"duplicate expanded attribute", root + ` xmlns:p="u" xmlns:q="u" p:a="1" q:a="2"/>`, ErrNotXML},
		{"undeclared attribute prefix", root + ` p:a="1"/>`, ErrUnsupported},
		{"prefix out of scope", root + `><a xmlns:p="u"/><p:b/></Invoice>`, ErrUnsupported},
		{"prefix undeclared", root + ` xmlns:p=""/>`, ErrNotXML},
		{"undefined entity", root + ">&nope;</Invoice>", ErrNotXML},
		{"other encoding", `<?xml version="1.0" encoding="ISO-8859-1"?>` + root + "/>", ErrUnsupported},
		{"UTF-16LE without BOM", "<\x00I\x00", ErrUnsupported},
		{"UTF-16BE without BOM", "\x00<\x00I", ErrUnsupported},
		{"UTF-16BE BOM", "\xFE\xFF\x00<", ErrUnsupported},
		{"directive inside root", root + "><!DOCTYPE x></Invoice>", ErrDirective},
		{"directive after root", root + "/><!ENTITY x \"y\">", ErrDirective},
		{"other root", `<Order xmlns="urn:x"/>`, ErrUnsupported},
		{"Invoice without namespace", `<Invoice/>`, ErrUnsupported},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if d, err := Parse([]byte(c.in)); d != nil || !errors.Is(err, c.want) {
				t.Fatalf("doc %v, err %v; want %v", d, err, c.want)
			}
		})
	}
}

func TestParseAccepts(t *testing.T) {
	depth64 := strings.Repeat("<a>", 63) + strings.Repeat("</a>", 63)
	mustParse(t, invoice(depth64))
	mustParse(t, []byte(`<?xml version="1.0"?><!-- c --><?pi x?>`+string(invoice(`<a xml:lang="en"/>`))+"\n<!-- c --><?pi y?>\n"))
}

func TestSizeLimit(t *testing.T) {
	pad := func(n int) []byte {
		base := invoice("<!---->")
		return invoice("<!--" + strings.Repeat("x", n-len(base)) + "-->")
	}
	if _, err := Parse(pad(MaxInput)); err != nil {
		t.Fatalf("exactly MaxInput: %v", err)
	}
	over := pad(MaxInput + 1)
	if _, err := Parse(over); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Parse: %v", err)
	}
	r := &countingReader{r: bytes.NewReader(append(over, make([]byte, 1<<20)...))}
	if _, err := ParseReader(r); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("ParseReader: %v", err)
	}
	if r.n > MaxInput+1 {
		t.Fatalf("read %d bytes, limit is MaxInput+1", r.n)
	}
}

type countingReader struct {
	r *bytes.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

func TestParseFileNeedsARegularFile(t *testing.T) {
	if _, err := ParseFile(t.TempDir()); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("directory: %v", err)
	}
	if _, err := ParseFile(filepath.Join(t.TempDir(), "missing.xml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing: %v", err)
	}
}

func TestInvoiceTaxTotal(t *testing.T) {
	sub := []TaxSubtotal{{}}
	cases := []struct {
		name string
		doc  Doc
		want string
	}{
		{"prefers subtotals", Doc{Currency: "SAR", TaxTotals: []TaxTotal{{CurrencyID: "SAR", TaxAmount: "a"}, {CurrencyID: "SAR", TaxAmount: "b", Subtotals: sub}}}, "b"},
		{"falls back to document currency", Doc{Currency: "EUR", TaxTotals: []TaxTotal{{CurrencyID: "SAR", TaxAmount: "a", Subtotals: sub}, {CurrencyID: "EUR", TaxAmount: "b"}}}, "b"},
		{"never the tax currency", Doc{Currency: "EUR", TaxCurrency: "SAR", TaxTotals: []TaxTotal{{CurrencyID: "SAR", TaxAmount: "a"}}}, ""},
		{"no document currency", Doc{TaxTotals: []TaxTotal{{TaxAmount: "a"}}}, ""},
		{"none", Doc{Currency: "SAR"}, ""},
	}
	for _, c := range cases {
		got, ok := c.doc.InvoiceTaxTotal()
		if ok != (c.want != "") || (ok && got.TaxAmount != c.want) {
			t.Errorf("%s: got %+v, %v", c.name, got, ok)
		}
	}
}

func TestIsSimplified(t *testing.T) {
	for name, want := range map[string][2]bool{
		"0100000": {false, true}, "0111111": {false, true}, "0200000": {true, true},
		"": {}, "0300000": {}, "02": {}, "02000000": {}, "0200002": {},
	} {
		simplified, known := (&Doc{TypeCodeName: name}).IsSimplified()
		if want != [2]bool{simplified, known} {
			t.Errorf("%q: simplified %v, known %v", name, simplified, known)
		}
	}
}

// Elements that UBL lets repeat are not ambiguity: the first one is read and
// nothing is reported.
func TestRepeatableElementsAreNotDuplicates(t *testing.T) {
	const scheme = `<cac:PartyTaxScheme><cbc:CompanyID>A</cbc:CompanyID><cac:TaxScheme><cbc:ID>VAT</cbc:ID></cac:TaxScheme></cac:PartyTaxScheme>`
	party := `<cac:Party>` +
		`<cac:PartyIdentification><cbc:ID>1</cbc:ID></cac:PartyIdentification><cac:PartyIdentification><cbc:ID>2</cbc:ID></cac:PartyIdentification>` +
		`<cac:PartyName><cbc:Name>first</cbc:Name></cac:PartyName><cac:PartyName><cbc:Name>second</cbc:Name></cac:PartyName>` +
		scheme + scheme +
		`<cac:PartyLegalEntity><cbc:RegistrationName>first</cbc:RegistrationName></cac:PartyLegalEntity>` +
		`<cac:PartyLegalEntity><cbc:RegistrationName>second</cbc:RegistrationName></cac:PartyLegalEntity></cac:Party>`
	ref := `<cac:AdditionalDocumentReference><cbc:ID>ICV</cbc:ID><cac:Attachment/><cac:Attachment/></cac:AdditionalDocumentReference>`
	sub := `<cac:TaxSubtotal><cbc:TaxAmount>1</cbc:TaxAmount><cac:TaxCategory><cbc:ID>S</cbc:ID></cac:TaxCategory><cac:TaxCategory><cbc:ID>Z</cbc:ID></cac:TaxCategory></cac:TaxSubtotal>`
	total := `<cac:TaxTotal><cbc:TaxAmount>1</cbc:TaxAmount>` + sub + sub + `</cac:TaxTotal>`
	line := `<cac:InvoiceLine><cbc:ID>1</cbc:ID><cac:AllowanceCharge/><cac:AllowanceCharge/><cac:Item><cbc:Name>n</cbc:Name>` +
		`<cac:ClassifiedTaxCategory><cbc:ID>S</cbc:ID></cac:ClassifiedTaxCategory><cac:ClassifiedTaxCategory><cbc:ID>Z</cbc:ID></cac:ClassifiedTaxCategory></cac:Item></cac:InvoiceLine>`
	d := mustParse(t, invoice(ref+ref+`<cac:AccountingSupplierParty>`+party+`</cac:AccountingSupplierParty>`+
		`<cac:AllowanceCharge/><cac:AllowanceCharge/>`+total+total+line+line))
	if len(d.Duplicates) != 0 {
		t.Fatalf("Duplicates %+v", d.Duplicates)
	}
	p := d.Supplier
	if p.TradingName != "first" || p.RegistrationName != "first" || len(p.OtherIDs) != 2 ||
		len(d.TaxTotals) != 2 || len(d.TaxTotals[0].Subtotals) != 2 || d.TaxTotals[0].Subtotals[0].Category != "S" ||
		len(d.Lines) != 2 || d.Lines[0].VATCategory != "S" {
		t.Fatalf("%+v", d)
	}
}

func TestTrueSingletonsAreDuplicates(t *testing.T) {
	const inv, line = "/ubl:Invoice/", "cac:InvoiceLine[1]/"
	twice := func(local string) string {
		return "<cbc:" + local + ">a</cbc:" + local + "><cbc:" + local + ">b</cbc:" + local + ">"
	}
	in := func(element, inner string) string { return "<cac:" + element + ">" + inner + "</cac:" + element + ">" }
	cases := map[string]string{
		inv + "cac:AccountingSupplierParty":                                                        in("AccountingSupplierParty", "") + in("AccountingSupplierParty", ""),
		inv + "cac:AccountingCustomerParty":                                                        in("AccountingCustomerParty", "") + in("AccountingCustomerParty", ""),
		inv + "cac:LegalMonetaryTotal":                                                             in("LegalMonetaryTotal", "") + in("LegalMonetaryTotal", ""),
		inv + "cac:LegalMonetaryTotal/cbc:PayableAmount":                                           in("LegalMonetaryTotal", twice("PayableAmount")),
		inv + "cac:TaxTotal[1]/cbc:TaxAmount":                                                      in("TaxTotal", twice("TaxAmount")),
		inv + "cac:TaxTotal[1]/cac:TaxSubtotal[1]/cbc:TaxableAmount":                               in("TaxTotal", in("TaxSubtotal", twice("TaxableAmount"))),
		inv + "cac:TaxTotal[1]/cac:TaxSubtotal[1]/cac:TaxCategory/cbc:Percent":                     in("TaxTotal", in("TaxSubtotal", in("TaxCategory", twice("Percent")))),
		inv + line + "cbc:LineExtensionAmount":                                                     in("InvoiceLine", twice("LineExtensionAmount")),
		inv + line + "cac:Item":                                                                    in("InvoiceLine", in("Item", "")+in("Item", "")),
		inv + line + "cac:Item/cbc:Name":                                                           in("InvoiceLine", in("Item", twice("Name"))),
		inv + line + "cac:Price/cbc:PriceAmount":                                                   in("InvoiceLine", in("Price", twice("PriceAmount"))),
		inv + "cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity[1]/cbc:RegistrationName": in("AccountingSupplierParty", in("Party", in("PartyLegalEntity", twice("RegistrationName")))),
		inv + "cac:AccountingSupplierParty/cac:Party/cac:PartyTaxScheme[1]/cbc:CompanyID":          in("AccountingSupplierParty", in("Party", in("PartyTaxScheme", twice("CompanyID")))),
	}
	for _, local := range []string{"ID", "UUID", "IssueDate", "IssueTime", "InvoiceTypeCode", "DocumentCurrencyCode", "CustomizationID", "ProfileID"} {
		cases[inv+"cbc:"+local] = twice(local)
	}
	for path, body := range cases {
		d := mustParse(t, invoice(body))
		if len(d.Duplicates) != 1 || d.Duplicates[0].Count != 2 {
			t.Errorf("%s: Duplicates %+v", path, d.Duplicates)
			continue
		}
		// Path indices of repeatable ancestors are not the point here.
		strip := strings.NewReplacer("[1]", "")
		if got := strip.Replace(d.Duplicates[0].Path); got != strip.Replace(path) {
			t.Errorf("path %s, want %s", got, path)
		}
	}
}

func TestPostalAddressAndSubtotalScheme(t *testing.T) {
	d := mustParse(t, invoice(`<cac:AccountingSupplierParty><cac:Party><cac:PostalAddress/></cac:Party></cac:AccountingSupplierParty>`+
		`<cac:AccountingCustomerParty><cac:Party/></cac:AccountingCustomerParty>`+
		`<cac:TaxTotal><cac:TaxSubtotal><cac:TaxCategory><cac:TaxScheme><cbc:ID>VAT</cbc:ID></cac:TaxScheme></cac:TaxCategory></cac:TaxSubtotal></cac:TaxTotal>`))
	if !d.Supplier.HasPostalAddress || d.Customer.HasPostalAddress || d.TaxTotals[0].Subtotals[0].TaxScheme != "VAT" {
		t.Fatalf("%+v", d)
	}
}
