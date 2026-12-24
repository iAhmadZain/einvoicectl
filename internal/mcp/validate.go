package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/iAhmadZain/einvoicectl/internal/report"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// validateSchema constrains the arguments; jsonschema struct tags would only
// describe them. The handler enforces the same constraints again.
var validateSchema = json.RawMessage(`{
  "type": "object",
  "description": "Give exactly one of xml or path (enforced by the server; no root-level oneOf so every client accepts the schema).",
  "properties": {
    "xml": {"type": "string", "description": "UBL 2.1 invoice XML text, at most 10 MiB. Give exactly one of xml or path."},
    "path": {"type": "string", "description": "path to a local .xml file (needs --allow-dir). Alternative to xml."},
    "profile": {"type": "string", "enum": ["auto", "en16931", "zatca"], "description": "default auto"}
  }
}`)

// validateIn uses pointers to tell an empty argument from an absent one.
type validateIn struct {
	XML     *string `json:"xml,omitempty"`
	Path    *string `json:"path,omitempty"`
	Profile string  `json:"profile,omitempty"`
}

func (h *handlers) validate(_ context.Context, _ *sdk.CallToolRequest, in validateIn) (*sdk.CallToolResult, report.Report, error) {
	fail := func(err error) (*sdk.CallToolResult, report.Report, error) {
		return nil, report.Report{}, errors.New(report.Sanitize(err.Error()))
	}
	if (in.XML == nil) == (in.Path == nil) {
		return fail(errors.New("give exactly one of xml and path"))
	}
	switch in.Profile {
	case "":
		in.Profile = "auto"
	case "auto", "en16931", "zatca":
	default:
		return fail(errors.New("profile must be one of auto, en16931, zatca"))
	}

	var (
		doc  *ubl.Doc
		file string
		err  error
	)
	switch {
	case in.XML != nil:
		if len(*in.XML) > ubl.MaxInput {
			return fail(ubl.ErrTooLarge)
		}
		doc, err = ubl.Parse([]byte(*in.XML))
	case h.allowDir == "":
		return fail(errors.New("path is disabled: start the server with --allow-dir <dir>, or pass xml"))
	default:
		var f *os.File
		if f, file, err = openAllowed(h.allowDir, *in.Path); err != nil {
			return fail(err)
		}
		defer f.Close()
		doc, err = ubl.ParseReader(f)
	}
	if err != nil {
		return fail(err)
	}
	return nil, report.New(doc, report.Options{File: file, Profile: in.Profile, Version: h.version, Now: time.Now()}), nil
}

// errPath is the one refusal for a path: it echoes nothing and does not tell
// whether a file outside the allowed directory exists.
var errPath = errors.New("path must name a readable regular .xml file inside the --allow-dir directory")

func resolveDir(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", dir)
	}
	return abs, nil
}

// openAllowed opens path, relative to dir if it is not absolute, and returns
// the file with its resolved name. os.Root keeps the open inside dir even if a
// link changes after the check.
func openAllowed(dir, path string) (*os.File, string, error) {
	if path == "" {
		return nil, "", errPath
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return nil, "", errPath
	}
	rel, err := filepath.Rel(dir, resolved)
	if err != nil || !filepath.IsLocal(rel) || !strings.EqualFold(filepath.Ext(resolved), ".xml") {
		return nil, "", errPath
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", errPath
	}
	defer root.Close()
	// O_NONBLOCK: opening a FIFO would otherwise wait for a writer.
	f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, "", errPath
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, "", errPath
	}
	return f, resolved, nil
}
