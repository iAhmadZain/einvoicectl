package zatca

import (
	"encoding/base64"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func b64(b ...byte) string { return base64.StdEncoding.EncodeToString(b) }

func TestDecodeValid(t *testing.T) {
	got, err := DecodeTLV(b64(1, 2, 'A', 'B', 4, 3, '1', '.', '5'))
	want := []Field{{Tag: 1, Length: 2, Value: "AB"}, {Tag: 4, Length: 3, Value: "1.5"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestDecodeBinaryTags(t *testing.T) {
	got, err := DecodeTLV(b64(6, 3, 0x00, 0xff, 0x1b, 9, 1, 'A'))
	want := []Field{{Tag: 6, Length: 3, Value: b64(0x00, 0xff, 0x1b), Binary: true}, {Tag: 9, Length: 1, Value: b64('A'), Binary: true}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestDecodeAcceptsXMLWhitespace(t *testing.T) {
	s := b64(1, 4, 'n', 'a', 'm', 'e')
	if _, err := DecodeTLV(" \n" + s[:4] + "\n  " + s[4:] + "\t"); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeRejects(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"empty":            {"", "empty"},
		"not base64":       {"!!!!", "not base64"},
		"truncated value":  {b64(1, 5, 'a', 'b'), "tag 1 declares 5 bytes but 2 remain"},
		"truncated header": {b64(1), "trailing byte"},
		"length zero":      {b64(1, 0), "tag 1 has length 0"},
		"overflow":         {b64(2, 255, 'a'), "tag 2 declares 255 bytes but 1 remain"},
		"trailing bytes":   {b64(1, 1, 'a', 0), "trailing byte"},
		"repeated tag":     {b64(1, 1, 'a', 1, 1, 'b'), "tag 1 appears twice"},
		"text not UTF-8":   {b64(1, 1, 0xff), "tag 1 is not UTF-8"},
	} {
		got, err := DecodeTLV(c.in)
		if got != nil || !errors.Is(err, ErrTLV) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %+v, %v; want an error containing %q", name, got, err, c.want)
		}
	}
}

func TestEncodeRoundTrips(t *testing.T) {
	fields := []Field{
		{Tag: 1, Length: 8, Value: "شركة"},
		{Tag: 2, Length: 255, Value: strings.Repeat("3", 255)},
		{Tag: 8, Length: 2, Value: b64(0, 1), Binary: true},
	}
	s, err := EncodeTLV(fields)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeTLV(s); err != nil || !reflect.DeepEqual(got, fields) {
		t.Fatalf("%+v, %v", got, err)
	}
	for _, bad := range []Field{{Tag: 1}, {Tag: 1, Value: strings.Repeat("x", 256)}, {Tag: 256, Value: "x"}, {Tag: 6, Value: "!", Binary: true}} {
		if _, err := EncodeTLV([]Field{bad}); err == nil {
			t.Errorf("EncodeTLV(%+v) succeeded", bad)
		}
	}
}
