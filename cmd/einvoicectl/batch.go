package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/iAhmadZain/einvoicectl/internal/cliargs"
	"github.com/iAhmadZain/einvoicectl/internal/report"
	"github.com/iAhmadZain/einvoicectl/internal/rules"
	"github.com/iAhmadZain/einvoicectl/internal/ubl"
)

// defaultMaxFiles bounds one batch run. A larger directory is refused as a
// whole rather than checked in part.
const defaultMaxFiles = 2000

// batchChoices lists the values of each batch flag; the first is the default.
var batchChoices = map[string][]string{
	"format":  {"jsonl", "text"},
	"profile": {"auto", "en16931", "zatca"},
	"fail-on": {"error", "warning", "never"},
}

// fileRow is the JSONL row of a file that was checked. Its fields mean what
// they do in the report of "check"; not_checked is left to the summary row.
type fileRow struct {
	File      string              `json:"file"` // base name, never a path
	Version   string              `json:"version"`
	Profile   string              `json:"profile"`
	Summary   rules.Summary       `json:"summary"`
	Skipped   []rules.SkippedRule `json:"skipped"`
	Findings  []rules.Finding     `json:"findings"`
	Truncated rules.Truncation    `json:"truncated"`
}

// parseErrorRow is the JSONL row of a file that could not be checked.
type parseErrorRow struct {
	File       string `json:"file"`
	Version    string `json:"version"`
	ParseError string `json:"parse_error"`
}

// batchSummary is the last JSONL row.
type batchSummary struct {
	Type              string   `json:"type"` // "summary"
	Version           string   `json:"version"`
	Ruleset           string   `json:"ruleset"`
	ProfileRequested  string   `json:"profile_requested"`
	Files             int      `json:"files"`
	Readable          int      `json:"readable"`
	ParseErrors       int      `json:"parse_errors"`
	Clean             int      `json:"clean"` // readable, no findings
	FilesWithErrors   int      `json:"files_with_errors"`
	FilesWithWarnings int      `json:"files_with_warnings"`
	SkippedEntries    int      `json:"skipped_entries"` // hidden or non-regular .xml entries
	Errors            int      `json:"errors"`
	Warnings          int      `json:"warnings"`
	NotChecked        []string `json:"not_checked"`
}

func batchArgs(args []string) (dir string, maxFiles int, flags map[string]string, err error) {
	spec := map[string]string{"max-files": cliargs.Value}
	for name := range batchChoices {
		spec[name] = cliargs.Value
	}
	pos, flags, err := cliargs.Parse(args, spec)
	if err != nil {
		return "", 0, nil, err
	}
	if len(pos) != 1 {
		return "", 0, nil, fmt.Errorf("needs one directory")
	}
	for _, name := range []string{"format", "profile", "fail-on"} {
		values := batchChoices[name]
		if v, set := flags[name]; !set {
			flags[name] = values[0]
		} else if !slices.Contains(values, v) {
			return "", 0, nil, fmt.Errorf("--%s must be one of %s", name, strings.Join(values, ", "))
		}
	}
	maxFiles = defaultMaxFiles
	if v, set := flags["max-files"]; set {
		if maxFiles, err = strconv.Atoi(v); err != nil || maxFiles < 1 {
			return "", 0, nil, fmt.Errorf("--max-files must be a positive number")
		}
	}
	return pos[0], maxFiles, flags, nil
}

// xmlFiles returns the names of the regular, not hidden .xml files directly in
// dir, sorted bytewise, and the number of other .xml entries (hidden files,
// symlinks, directories and so on).
func xmlFiles(dir string) (names []string, skipped int, err error) {
	entries, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return nil, 0, err
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case !strings.EqualFold(filepath.Ext(name), ".xml"):
		case strings.HasPrefix(name, ".") || !e.Type().IsRegular():
			skipped++
		default:
			names = append(names, name)
		}
	}
	return names, skipped, nil
}

// parseError describes err without the path of the file.
func parseError(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return report.Sanitize("cannot read file: " + pathErr.Err.Error())
	}
	return report.Sanitize(err.Error())
}

func runBatch(args []string, stdout, stderr io.Writer) int {
	fail := func(code int, err error) int {
		fmt.Fprintf(stderr, "einvoicectl: batch: %s\n", printable(err.Error()))
		return code
	}
	dir, maxFiles, flags, err := batchArgs(args)
	if err != nil {
		return fail(exitUsage, err)
	}
	names, skipped, err := xmlFiles(dir)
	switch {
	case err != nil:
		return fail(exitUsage, err)
	case len(names) == 0:
		return fail(exitUsage, fmt.Errorf("no .xml files in the directory"))
	case len(names) > maxFiles:
		return fail(exitUsage, fmt.Errorf("%d .xml files, more than --max-files %d; nothing was checked", len(names), maxFiles))
	}

	info, _ := debug.ReadBuildInfo()
	ver := resolveVersion(version, info)
	text := flags["format"] == "text"
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)

	sum := batchSummary{
		Type:             "summary",
		Version:          ver,
		ProfileRequested: flags["profile"],
		Files:            len(names),
		SkippedEntries:   skipped,
	}
	atThreshold := false
	for _, name := range names {
		var row any
		var block strings.Builder
		doc, err := ubl.ParseFile(filepath.Join(dir, name))
		if err != nil {
			sum.ParseErrors++
			// Whatever --fail-on says, a file that was not checked is not clean.
			atThreshold = true
			message := parseError(err)
			row = parseErrorRow{File: name, Version: ver, ParseError: message}
			fmt.Fprintf(&block, "%s: not read: %s\n", report.Sanitize(name), message)
		} else {
			r := report.New(doc, report.Options{File: name, Profile: flags["profile"], Version: ver, Now: time.Now()})
			sum.Ruleset, sum.NotChecked = r.Ruleset, r.NotChecked
			sum.add(r.Summary)
			atThreshold = atThreshold || report.ExitCode(r, flags["fail-on"]) != 0
			row = fileRow{
				File: name, Version: ver, Profile: r.ProfileResolved, Summary: r.Summary,
				Skipped: r.Skipped, Findings: r.Findings, Truncated: r.Truncated,
			}
			writeFileText(&block, report.Sanitize(name), r)
		}
		if text {
			_, err = io.WriteString(stdout, block.String())
		} else {
			err = enc.Encode(row)
		}
		if err != nil {
			return fail(exitInternal, err)
		}
	}
	// No file was readable: the ruleset and limits still belong in the output.
	if sum.Readable == 0 {
		r := report.New(&ubl.Doc{}, report.Options{Profile: flags["profile"], Version: ver})
		sum.Ruleset, sum.NotChecked = r.Ruleset, r.NotChecked
	}
	if text {
		err = writeSummaryText(stdout, sum)
	} else {
		err = enc.Encode(sum)
	}
	if err != nil {
		return fail(exitInternal, err)
	}
	if atThreshold {
		return exitFindings
	}
	return exitOK
}

// add counts one readable file.
func (s *batchSummary) add(file rules.Summary) {
	s.Readable++
	s.Errors += file.Errors
	s.Warnings += file.Warnings
	if file.Errors > 0 {
		s.FilesWithErrors++
	}
	if file.Warnings > 0 {
		s.FilesWithWarnings++
	}
	if file.Errors == 0 && file.Warnings == 0 {
		s.Clean++
	}
}

func writeFileText(b *strings.Builder, name string, r report.Report) {
	s := r.Summary
	if s.Errors == 0 && s.Warnings == 0 {
		fmt.Fprintf(b, "%s: no findings", name)
	} else {
		fmt.Fprintf(b, "%s: %d errors, %d warnings", name, s.Errors, s.Warnings)
	}
	fmt.Fprintf(b, " (%d rules skipped, profile %s)\n", s.RulesSkipped, r.ProfileResolved)
	for _, f := range r.Findings {
		mark := "✗"
		if f.Severity == rules.SeverityWarning {
			mark = "!"
		}
		fmt.Fprintf(b, "  %s %s  %s  %s\n", mark, f.RuleID, f.Location, f.Message)
	}
	if n := r.Truncated.FindingsOmitted; n > 0 {
		fmt.Fprintf(b, "  … %d findings not listed (rules: %s)\n", n, strings.Join(r.Truncated.RulesTruncated, ", "))
	}
}

func writeSummaryText(w io.Writer, s batchSummary) error {
	var b strings.Builder
	fmt.Fprintf(&b, "\n%d files: %d read, %d not read; %d with no findings, %d with errors, %d with warnings\n",
		s.Files, s.Readable, s.ParseErrors, s.Clean, s.FilesWithErrors, s.FilesWithWarnings)
	if s.SkippedEntries > 0 {
		fmt.Fprintf(&b, "%d hidden or non-regular .xml entries ignored\n", s.SkippedEntries)
	}
	fmt.Fprintf(&b, "%d errors, %d warnings · %s · einvoicectl %s\n", s.Errors, s.Warnings, s.Ruleset, s.Version)
	b.WriteString("no findings means only none in the rules run; this is not a compliance certificate\n")
	b.WriteString("not checked:\n")
	for _, n := range s.NotChecked {
		fmt.Fprintf(&b, "  - %s\n", n)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
