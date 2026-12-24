// Package zatca decodes and encodes the TLV payload of the ZATCA QR code
// (Security Features Implementation Standards v1.2, section 4). It is a codec
// only: it verifies no hash, signature or certificate.
package zatca

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// textTags is the last tag whose value is UTF-8 text; later ones are binary.
const textTags = 5

// ErrTLV is matched by every decoding error.
var ErrTLV = errors.New("malformed QR TLV")

// Field is one tag-length-value entry.
type Field struct {
	Tag    int    `json:"tag"`
	Length int    `json:"length"` // bytes in the payload
	Value  string `json:"value"`  // text for tags 1–5, else standard base64
	Binary bool   `json:"binary,omitempty"`
}

func errorf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrTLV}, args...)...)
}

// DecodeTLV decodes base64 text into fields: one byte of tag, one of length,
// then the value. XML whitespace in the base64 is ignored.
func DecodeTLV(s string) ([]Field, error) {
	b, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		return nil, errorf("not base64")
	}
	if len(b) == 0 {
		return nil, errorf("payload is empty")
	}
	var fields []Field
	var seen [256]bool
	for len(b) > 0 {
		if len(b) < 2 {
			return nil, errorf("one trailing byte after the last field")
		}
		tag, length := int(b[0]), int(b[1])
		switch b = b[2:]; {
		case length == 0:
			return nil, errorf("tag %d has length 0", tag)
		case length > len(b):
			return nil, errorf("tag %d declares %d bytes but %d remain", tag, length, len(b))
		case seen[tag]:
			return nil, errorf("tag %d appears twice", tag)
		}
		seen[tag] = true
		f := Field{Tag: tag, Length: length, Binary: tag < 1 || tag > textTags}
		switch value := b[:length]; {
		case f.Binary:
			f.Value = base64.StdEncoding.EncodeToString(value)
		case !utf8.Valid(value):
			return nil, errorf("tag %d is not UTF-8", tag)
		default:
			f.Value = string(value)
		}
		fields = append(fields, f)
		b = b[length:]
	}
	return fields, nil
}

// EncodeTLV is the inverse of DecodeTLV, for tests and fixtures. Field.Length
// is ignored.
func EncodeTLV(fields []Field) (string, error) {
	var out []byte
	for _, f := range fields {
		value := []byte(f.Value)
		if f.Binary {
			b, err := base64.StdEncoding.DecodeString(f.Value)
			if err != nil {
				return "", errorf("tag %d: value is not base64", f.Tag)
			}
			value = b
		}
		if f.Tag < 0 || f.Tag > 255 || len(value) == 0 || len(value) > 255 {
			return "", errorf("tag %d with %d bytes cannot be encoded", f.Tag, len(value))
		}
		out = append(out, byte(f.Tag), byte(len(value)))
		out = append(out, value...)
	}
	return base64.StdEncoding.EncodeToString(out), nil
}
