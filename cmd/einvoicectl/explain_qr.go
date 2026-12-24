package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/iAhmadZain/einvoicectl/internal/cliargs"
	"github.com/iAhmadZain/einvoicectl/internal/rules"
	"github.com/iAhmadZain/einvoicectl/internal/zatca"
)

// maxQRFile bounds a file holding a QR payload; 255 tags of 255 bytes fit well
// within it.
const maxQRFile = 128 << 10

func view(r rules.Rule) ruleView {
	return ruleView{r.ID, r.Title, r.Family, r.Profiles, r.Severity, r.Reference, r.Explanation}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func runExplain(args []string, stdout, stderr io.Writer) int {
	fail := func(code int, format string, a ...any) int {
		fmt.Fprintf(stderr, "einvoicectl: explain: %s\n", printable(fmt.Sprintf(format, a...)))
		return code
	}
	pos, flags, err := cliargs.Parse(args, map[string]string{"json": cliargs.Bool})
	if err != nil {
		return fail(exitUsage, "%v", err)
	}
	if len(pos) != 1 {
		return fail(exitUsage, "needs one rule ID, such as EINV-CO-017")
	}
	id := strings.ToUpper(pos[0])
	r, ok := rules.Find(id)
	if guard := rules.ParseGuard(); id == guard.ID {
		r, ok = guard, true
	}
	if !ok {
		return fail(exitUsage, "unknown rule %q; see \"einvoicectl rules\"", pos[0])
	}
	if flags["json"] == "true" {
		if err := writeJSON(stdout, view(r)); err != nil {
			return fail(exitInternal, "%v", err)
		}
		return exitOK
	}
	profiles := make([]string, len(r.Profiles))
	for i, p := range r.Profiles {
		profiles[i] = string(p)
	}
	fmt.Fprintf(stdout, "%s  %s\n%s · %s · profiles %s\nreference: %s\n\n%s\n",
		r.ID, r.Title, r.Family, r.Severity, strings.Join(profiles, ", "), r.Reference, r.Explanation)
	return exitOK
}

// qrInput returns the contents of arg if it names a file, else arg itself.
func qrInput(arg string) (string, error) {
	info, err := os.Stat(arg)
	if err != nil {
		return arg, nil // not a file: the payload itself
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	f, err := os.Open(arg)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxQRFile+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxQRFile {
		return "", errors.New("file is too large for a QR payload")
	}
	return string(b), nil
}

func runQR(args []string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		fmt.Fprintf(stderr, "einvoicectl: qr: %s\n", printable(err.Error()))
		return code
	}
	pos, flags, err := cliargs.Parse(args, map[string]string{"json": cliargs.Bool, "format": cliargs.Value})
	if err != nil {
		return fail(exitUsage, err)
	}
	if f, set := flags["format"]; set && !slices.Contains([]string{"text", "json"}, f) {
		return fail(exitUsage, errors.New("--format must be one of text, json"))
	}
	if len(pos) != 2 || pos[0] != "decode" {
		return fail(exitUsage, errors.New("usage: qr decode <base64|file> [--json]"))
	}
	input, err := qrInput(pos[1])
	if err != nil {
		return fail(exitUsage, err)
	}
	fields, err := zatca.DecodeTLV(input)
	if err != nil {
		return fail(exitUsage, err)
	}
	const note = "decoded only; nothing is verified"
	if flags["json"] == "true" || flags["format"] == "json" {
		out := struct {
			Fields []zatca.Field `json:"fields"`
			Note   string        `json:"note"`
		}{fields, note}
		if err := writeJSON(stdout, out); err != nil {
			return fail(exitInternal, err)
		}
		return exitOK
	}
	for _, f := range fields {
		kind := ""
		if f.Binary {
			kind = " base64"
		}
		fmt.Fprintf(stdout, "tag %d  (%d bytes%s)  %s\n", f.Tag, f.Length, kind, printable(f.Value))
	}
	fmt.Fprintln(stdout, note)
	return exitOK
}
