package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/rules"
	"github.com/iAhmadZain/einvoicectl/internal/zatca"
)

func TestExplain(t *testing.T) {
	code, out, errOut := exec("explain", "EINV-CO-017")
	for _, want := range []string{"EINV-CO-017", "BR-CO-17", "arithmetic", "en16931, zatca", "cbc:TaxAmount"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q: %s", want, out)
		}
	}
	if code != 0 || errOut != "" {
		t.Fatalf("code %d, stderr %q", code, errOut)
	}
	code, out, _ = exec("explain", "--json", "einv-qr-001")
	var v rules.Info
	if err := json.Unmarshal([]byte(out), &v); err != nil || code != 0 || v.ID != "EINV-QR-001" || v.Family != "qr" {
		t.Fatalf("code %d, %v, %s", code, err, out)
	}
	if code, out, _ := exec("explain", "EINV-P-001"); code != 0 || !strings.Contains(out, "once") {
		t.Fatalf("parse guard: code %d, %s", code, out)
	}
	for _, args := range [][]string{{"explain"}, {"explain", "EINV-XX-999"}, {"explain", "a", "b"}} {
		if code, out, errOut := exec(args...); code != 2 || out != "" || errOut == "" {
			t.Errorf("%q: code %d, %q, %q", args, code, out, errOut)
		}
	}
}

func TestQRDecode(t *testing.T) {
	payload, err := zatca.EncodeTLV([]zatca.Field{
		{Tag: 1, Value: "Example \x1b[31mTrading"}, {Tag: 4, Value: "103.50"}, {Tag: 6, Value: "AAEC", Binary: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "qr.txt")
	if err := os.WriteFile(file, []byte(payload+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{payload, file} {
		code, out, errOut := exec("qr", "decode", arg)
		if code != 0 || errOut != "" || strings.Contains(out, "\x1b") || !strings.Contains(out, "103.50") ||
			!strings.Contains(out, "AAEC") || !strings.Contains(out, "nothing is verified") {
			t.Fatalf("code %d, %q, %q", code, out, errOut)
		}
	}
	for _, flags := range [][]string{{"--json"}, {"--format", "json"}} {
		code, out, _ := exec(append([]string{"qr", "decode", payload}, flags...)...)
		var got struct{ Fields []zatca.Field }
		if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 || len(got.Fields) != 3 || !got.Fields[2].Binary {
			t.Fatalf("%v: code %d, %v, %s", flags, code, err, out)
		}
	}
	for _, args := range [][]string{
		{"qr"}, {"qr", "encode", payload}, {"qr", "decode"}, {"qr", "decode", "AAAA"},
		{"qr", "decode", payload, "--format", "xml"}, {"qr", "decode", t.TempDir()},
	} {
		if code, out, errOut := exec(args...); code != 2 || out != "" || errOut == "" {
			t.Errorf("%q: code %d, %q, %q", args, code, out, errOut)
		}
	}
}
