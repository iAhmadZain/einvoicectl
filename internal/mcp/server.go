// Package mcp serves the checks as Model Context Protocol tools over stdio. It
// makes no network calls. Standard output carries the protocol only.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime/debug"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/iAhmadZain/einvoicectl/internal/rules"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// maxLine bounds one inbound message. The SDK's default of 16 MiB is too small
// for an invoice of ubl.MaxInput bytes: a client may escape one byte as six.
const maxLine = 6*ubl.MaxInput + 1<<20

// Options configure the server.
type Options struct {
	Version  string
	AllowDir string    // enables the path argument of validate_invoice
	Log      io.Writer // default os.Stderr
}

type handlers struct {
	version  string
	allowDir string // absolute, symlinks resolved; empty disables path
}

// New builds the server with its four tools.
func New(o Options) (*sdk.Server, error) {
	if o.Log == nil {
		o.Log = os.Stderr
	}
	h := &handlers{version: o.Version}
	if o.AllowDir != "" {
		dir, err := resolveDir(o.AllowDir)
		if err != nil {
			return nil, fmt.Errorf("--allow-dir: %w", err)
		}
		h.allowDir = dir
	}
	s := sdk.NewServer(&sdk.Implementation{Name: "einvoicectl", Version: o.Version}, &sdk.ServerOptions{
		Logger: slog.New(slog.NewTextHandler(o.Log, &slog.HandlerOptions{Level: slog.LevelWarn})),
	})

	limits := fmt.Sprintf(" Limits: a pre-check for a subset of %d rules of EN 16931 / ZATCA UBL; "+
		"no hash or signature verification; no XSD or Schematron; never submits to Fatoora, Peppol, KSeF or SDI. "+
		"A clean result is not proof of compliance.", rules.Count())

	addTool(s, o.Log, &sdk.Tool{
		Name: "validate_invoice",
		Description: "Check one UBL 2.1 Invoice, given as XML text (xml) or, if the server was started with --allow-dir, " +
			"as a file path (path). Give exactly one. Findings may quote values from the invoice." + limits,
		InputSchema: validateSchema,
	}, h.validate)
	addTool(s, o.Log, &sdk.Tool{
		Name:        "explain_rule",
		Description: "Describe one rule by its ID, such as EINV-CO-017: what it checks, its source and how to fix a finding." + limits,
	}, explainRule)
	addTool(s, o.Log, &sdk.Tool{
		Name:        "list_rules",
		Description: "List the rules, optionally by family." + limits,
		InputSchema: listSchema(),
	}, listRules)
	addTool(s, o.Log, &sdk.Tool{
		Name: "decode_zatca_qr",
		Description: "Decode the base64 TLV payload of a ZATCA QR code into its fields. Decoding only: nothing in it is verified." +
			limits,
	}, decodeQR)
	return s, nil
}

// Serve runs the server on in and out until the client closes in.
func Serve(ctx context.Context, o Options, in io.Reader, out io.Writer) error {
	s, err := New(o)
	if err != nil {
		return err
	}
	return s.Run(ctx, &sdk.IOTransport{Reader: io.NopCloser(in), Writer: nopCloser{out}, MaxLineLength: maxLine})
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func addTool[In, Out any](s *sdk.Server, log io.Writer, t *sdk.Tool, h sdk.ToolHandlerFor[In, Out]) {
	sdk.AddTool(s, t, recovered(log, t.Name, h))
}

// recovered turns a panic in h into an error result. The SDK runs handlers on
// its own goroutines, where the recover in main does not reach.
func recovered[In, Out any](log io.Writer, name string, h sdk.ToolHandlerFor[In, Out]) sdk.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, req *sdk.CallToolRequest, in In) (res *sdk.CallToolResult, out Out, err error) {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(log, "einvoicectl: mcp: panic in %s: %v\n%s", name, r, debug.Stack())
				var zero Out
				res, out, err = nil, zero, errors.New("internal error")
			}
		}()
		return h(ctx, req, in)
	}
}
