package main

import (
	"fmt"
	"io"
	"runtime/debug"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/iAhmadZain/einvoicectl/internal/cliargs"
	"github.com/iAhmadZain/einvoicectl/internal/report"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// choices lists the values of each check flag; the first is the default.
var choices = map[string][]string{
	"format":  {"text", "json"},
	"profile": {"auto", "en16931", "zatca"},
	"fail-on": {"error", "warning", "never"},
}

func checkArgs(args []string) (file string, flags map[string]string, err error) {
	spec := map[string]string{}
	for name := range choices {
		spec[name] = cliargs.Value
	}
	pos, flags, err := cliargs.Parse(args, spec)
	if err != nil {
		return "", nil, err
	}
	if len(pos) != 1 {
		return "", nil, fmt.Errorf("needs one file, or - for stdin")
	}
	for _, name := range []string{"format", "profile", "fail-on"} {
		values := choices[name]
		if v, set := flags[name]; !set {
			flags[name] = values[0]
		} else if !slices.Contains(values, v) {
			return "", nil, fmt.Errorf("--%s must be one of %s", name, strings.Join(values, ", "))
		}
	}
	return pos[0], flags, nil
}

func runCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		fmt.Fprintf(stderr, "einvoicectl: check: %s\n", printable(err.Error()))
		return code
	}
	file, flags, err := checkArgs(args)
	if err != nil {
		return fail(exitUsage, err)
	}

	var doc *ubl.Doc
	if file == "-" {
		file = ""
		doc, err = ubl.ParseReader(stdin)
	} else {
		doc, err = ubl.ParseFile(file)
	}
	if err != nil {
		return fail(exitUsage, err)
	}

	info, _ := debug.ReadBuildInfo()
	r := report.New(doc, report.Options{
		File:    file,
		Profile: flags["profile"],
		Version: resolveVersion(version, info),
		Now:     time.Now(),
	})
	write := report.WriteText
	if flags["format"] == "json" {
		write = report.WriteJSON
	}
	if err := write(stdout, r); err != nil {
		return fail(exitInternal, err)
	}
	if report.ExitCode(r, flags["fail-on"]) != 0 {
		return exitFindings
	}
	return exitOK
}

// printable drops control characters: errors can quote the input.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
