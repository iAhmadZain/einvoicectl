package rules

import (
	"encoding/base64"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/ubl"
	"github.com/iAhmadZain/einvoicectl/internal/zatca"
)

// qrPayload encodes synthetic fields matching okDoc, after edit. An empty
// value drops the tag.
func qrPayload(t *testing.T, edit map[int]string) *string {
	t.Helper()
	binary := base64.StdEncoding.EncodeToString([]byte("synthetic, not a signature"))
	values := []string{"Example Trading Est.", "300000000000003", "2026-01-15T10:30:00", "115.00", "15.00", binary, binary, binary, binary}
	var fields []zatca.Field
	for i, v := range values {
		if changed, ok := edit[i+1]; ok {
			v = changed
		}
		if v != "" {
			fields = append(fields, zatca.Field{Tag: i + 1, Value: v, Binary: i >= 5})
		}
	}
	s, err := zatca.EncodeTLV(fields)
	if err != nil {
		t.Fatal(err)
	}
	return &s
}

func TestQRRules(t *testing.T) {
	standard := func(d *ubl.Doc) { d.TypeCodeName = "0100000" }
	simplified := func(d *ubl.Doc) { d.TypeCodeName = "0200000" }
	unknown := func(d *ubl.Doc) { d.TypeCodeName = "" }
	none := func(d *ubl.Doc) { d.QR = nil }
	junk := func(d *ubl.Doc) { s := "AAAA"; d.QR = &s }
	tags := func(edit map[int]string) func(*ubl.Doc) {
		return func(d *ubl.Doc) { d.QR = qrPayload(t, edit) }
	}
	cases := []struct {
		id, name string
		edit     []func(*ubl.Doc)
		status   Status
		want     string
	}{
		{"EINV-QR-001", "ok", nil, Pass, ""},
		{"EINV-QR-001", "offset timestamp", []func(*ubl.Doc){tags(map[int]string{3: "2026-01-15T10:30:00+03:00"})}, Pass, ""},
		{"EINV-QR-001", "Z timestamp", []func(*ubl.Doc){tags(map[int]string{3: "2026-01-15T07:30:00Z"})}, Pass, ""},
		{"EINV-QR-001", "simplified without QR", []func(*ubl.Doc){simplified, none}, Fail, "missing"},
		{"EINV-QR-001", "unknown subtype without QR", []func(*ubl.Doc){unknown, none}, Fail, "missing"},
		{"EINV-QR-001", "standard without QR", []func(*ubl.Doc){standard, none}, Skipped, "clearance"},
		{"EINV-QR-001", "malformed", []func(*ubl.Doc){junk}, Fail, "malformed QR TLV"},
		{"EINV-QR-001", "no tag 4", []func(*ubl.Doc){tags(map[int]string{4: ""})}, Fail, "tag 4"},
		{"EINV-QR-001", "blank seller", []func(*ubl.Doc){tags(map[int]string{1: " "})}, Fail, "tag 1"},
		{"EINV-QR-001", "bad VAT", []func(*ubl.Doc){tags(map[int]string{2: "123"})}, Fail, "tag 2"},
		{"EINV-QR-001", "date only", []func(*ubl.Doc){tags(map[int]string{3: "2026-01-15"})}, Fail, "tag 3"},
		{"EINV-QR-001", "comma amount", []func(*ubl.Doc){tags(map[int]string{4: "115,00"})}, Fail, "tag 4"},
		{"EINV-QR-001", "bad VAT total", []func(*ubl.Doc){tags(map[int]string{5: "x"})}, Fail, "tag 5"},

		{"EINV-QR-002", "ok", nil, Pass, ""},
		{"EINV-QR-002", "numeric equality", []func(*ubl.Doc){tags(map[int]string{4: "115", 5: "15.000"})}, Pass, ""},
		{"EINV-QR-002", "same instant in UTC", []func(*ubl.Doc){tags(map[int]string{3: "2026-01-15T07:30:00Z"})}, Pass, ""},
		{"EINV-QR-002", "both in UTC", []func(*ubl.Doc){tags(map[int]string{3: "2026-01-15T10:30:00Z"}), func(d *ubl.Doc) { d.IssueTime = "10:30:00Z" }}, Pass, ""},
		{"EINV-QR-002", "no issue time", []func(*ubl.Doc){func(d *ubl.Doc) { d.IssueTime = "" }}, Pass, ""},
		{"EINV-QR-002", "total", []func(*ubl.Doc){tags(map[int]string{4: "115.01"})}, Fail, "BT-112"},
		{"EINV-QR-002", "VAT total", []func(*ubl.Doc){tags(map[int]string{5: "14.00"})}, Fail, "BT-110"},
		{"EINV-QR-002", "date", []func(*ubl.Doc){tags(map[int]string{3: "2026-01-16T10:30:00"})}, Fail, "tag 3"},
		{"EINV-QR-002", "no QR", []func(*ubl.Doc){none}, Skipped, "QR"},
		{"EINV-QR-002", "malformed", []func(*ubl.Doc){junk}, Skipped, "QR"},
		{"EINV-QR-002", "no XML total", []func(*ubl.Doc){func(d *ubl.Doc) { d.Totals.TaxInclusive = "" }}, Skipped, "TaxInclusiveAmount"},

		{"EINV-QR-003", "standard", []func(*ubl.Doc){standard, tags(map[int]string{9: ""})}, Pass, ""},
		{"EINV-QR-003", "simplified", []func(*ubl.Doc){simplified}, Pass, ""},
		{"EINV-QR-003", "simplified without tag 9", []func(*ubl.Doc){simplified, tags(map[int]string{9: ""})}, Fail, "tag 9"},
		{"EINV-QR-003", "no signature tags", []func(*ubl.Doc){tags(map[int]string{6: "", 7: "", 8: "", 9: ""})}, Fail, "tag 8"},
		{"EINV-QR-003", "unknown subtype", []func(*ubl.Doc){unknown}, Skipped, "subtype"},
		{"EINV-QR-003", "no QR", []func(*ubl.Doc){none}, Skipped, "QR"},
	}
	for _, c := range cases {
		t.Run(c.id+" "+c.name, func(t *testing.T) {
			d := okDoc()
			d.QR = qrPayload(t, nil)
			for _, edit := range c.edit {
				edit(d)
			}
			wantOutcome(t, checkAs(t, c.id, d, ZATCA), c.status, c.want)
		})
	}
}

func TestQRDateMatchWithOtherTimeIsAWarning(t *testing.T) {
	d := okDoc()
	d.QR = qrPayload(t, map[int]string{3: "2026-01-15T11:00:00"})
	o := checkAs(t, "EINV-QR-002", d, ZATCA)
	if o.Status != Fail || len(o.Findings) != 1 || o.Findings[0].Severity != SeverityWarning {
		t.Fatalf("%+v", o)
	}
	if _, _, sum, _ := Run(d, ZATCA); sum.Warnings != 1 {
		t.Fatalf("%+v", sum)
	}
}

func TestQRRulesAreZATCAOnly(t *testing.T) {
	_, _, en, _ := Run(okDoc(), EN16931)
	_, _, za, _ := Run(okDoc(), ZATCA)
	if en.RulesRun != 17 || za.RulesRun != 22 || Count() != 22 {
		t.Fatalf("en16931 %d, zatca %d, catalog %d", en.RulesRun, za.RulesRun, Count())
	}
}
