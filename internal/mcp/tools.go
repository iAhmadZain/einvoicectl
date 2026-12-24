package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/iAhmadZain/einvoicectl/internal/report"
	"github.com/iAhmadZain/einvoicectl/internal/rules"
	"github.com/iAhmadZain/einvoicectl/internal/zatca"
)

// maxQR bounds a QR payload; 255 tags of 255 bytes fit well within it.
const maxQR = 128 << 10

type explainIn struct {
	RuleID string `json:"rule_id" jsonschema:"rule ID, such as EINV-CO-017"`
}

func explainRule(_ context.Context, _ *sdk.CallToolRequest, in explainIn) (*sdk.CallToolResult, rules.Info, error) {
	r, ok := rules.Lookup(in.RuleID)
	if !ok {
		return nil, rules.Info{}, fmt.Errorf("unknown rule %q; see list_rules", report.Sanitize(in.RuleID))
	}
	return nil, r.Info(), nil
}

type listIn struct {
	Family      string `json:"family,omitempty"`
	Implemented *bool  `json:"implemented,omitempty"`
}

type listOut struct {
	Rules []rules.Info `json:"rules"`
}

func listSchema() json.RawMessage {
	b, err := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"family":      map[string]any{"type": "string", "enum": rules.Families()},
			"implemented": map[string]any{"type": "boolean", "description": "every listed rule is implemented, so false lists none"},
		},
	})
	if err != nil {
		panic(err)
	}
	return b
}

func listRules(_ context.Context, _ *sdk.CallToolRequest, in listIn) (*sdk.CallToolResult, listOut, error) {
	out := listOut{Rules: []rules.Info{}}
	if in.Family != "" && !slices.Contains(rules.Families(), in.Family) {
		return nil, out, errors.New("family must be one of " + strings.Join(rules.Families(), ", "))
	}
	if in.Implemented != nil && !*in.Implemented {
		return nil, out, nil // the catalog holds implemented rules only
	}
	for _, r := range rules.All() {
		if in.Family == "" || r.Family == in.Family {
			out.Rules = append(out.Rules, r.Info())
		}
	}
	return nil, out, nil
}

type qrIn struct {
	QR string `json:"qr" jsonschema:"base64 TLV payload of the QR code"`
}

type qrOut struct {
	Fields   []zatca.Field `json:"fields"`
	Findings []string      `json:"findings"` // why the payload could not be decoded
	Note     string        `json:"note"`
}

func decodeQR(_ context.Context, _ *sdk.CallToolRequest, in qrIn) (*sdk.CallToolResult, qrOut, error) {
	out := qrOut{Fields: []zatca.Field{}, Findings: []string{}, Note: "decoded only; nothing is verified"}
	if len(in.QR) > maxQR {
		return nil, out, errors.New("qr is too large for a QR payload")
	}
	fields, err := zatca.DecodeTLV(in.QR)
	if err != nil {
		out.Findings = append(out.Findings, report.Sanitize(err.Error()))
		return nil, out, nil
	}
	for _, f := range fields {
		if !f.Binary { // base64 needs no cleaning and must not be cut
			f.Value = report.Sanitize(f.Value)
		}
		out.Fields = append(out.Fields, f)
	}
	return nil, out, nil
}
