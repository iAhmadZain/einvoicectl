package main

import (
	"encoding/json"
	"fmt"
	"io"
	"runtime/debug"

	"github.com/iAhmadZain/einvoicectl/internal/cliargs"
	"github.com/iAhmadZain/einvoicectl/internal/rules"
)

const usage = `usage: einvoicectl <command> [flags]

commands:
  check <file|->     check one UBL invoice; "-" reads stdin
      --format text|json             (default text)
      --profile auto|en16931|zatca   (default auto)
      --fail-on error|warning|never  (default error)
  batch <dir>        check every .xml file directly in <dir>
      --format jsonl|text            (default jsonl)
      --profile auto|en16931|zatca   (default auto)
      --fail-on error|warning|never  (default error)
      --max-files <n>                (default 2000)
  version            print the version
  rules [--json]     list implemented rules
  explain <id>       describe one rule (--json)
  qr decode <base64|file>
                     print the fields of a ZATCA QR payload (--json)
  mcp [--allow-dir <dir>]
                     serve MCP on stdio; --allow-dir lets validate_invoice
                     read .xml files under <dir>

exit codes: 0 clean, 1 findings at --fail-on, 2 usage or unreadable input, 3 internal
batch: a file that cannot be read gets its own row and exit code 1
`

// run dispatches args[0] and returns the process exit code.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	switch cmd, rest := args[0], args[1:]; cmd {
	case "version":
		return runVersion(rest, stdout, stderr)
	case "rules":
		return runRules(rest, stdout, stderr)
	case "check":
		return runCheck(rest, stdin, stdout, stderr)
	case "explain":
		return runExplain(rest, stdout, stderr)
	case "qr":
		return runQR(rest, stdout, stderr)
	case "mcp":
		return runMCP(rest, stdin, stdout, stderr)
	case "batch":
		return runBatch(rest, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "einvoicectl: unknown command %q\n%s", cmd, usage)
		return exitUsage
	}
}

// parseFlags parses the arguments of a command that takes no positionals.
func parseFlags(cmd string, args []string, spec map[string]string, stderr io.Writer) (map[string]string, bool) {
	pos, flags, err := cliargs.Parse(args, spec)
	if err == nil && len(pos) > 0 {
		err = fmt.Errorf("takes no arguments, got %q", pos[0])
	}
	if err != nil {
		fmt.Fprintf(stderr, "einvoicectl: %s: %v\n", cmd, err)
		return nil, false
	}
	return flags, true
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	if _, ok := parseFlags("version", args, nil, stderr); !ok {
		return exitUsage
	}
	info, _ := debug.ReadBuildInfo()
	fmt.Fprintln(stdout, resolveVersion(version, info))
	return exitOK
}

func runRules(args []string, stdout, stderr io.Writer) int {
	flags, ok := parseFlags("rules", args, map[string]string{"json": cliargs.Bool}, stderr)
	if !ok {
		return exitUsage
	}
	all := rules.All()
	if flags["json"] == "true" {
		views := make([]rules.Info, 0, len(all)) // [] rather than null when empty
		for _, r := range all {
			views = append(views, r.Info())
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(views); err != nil {
			fmt.Fprintf(stderr, "einvoicectl: rules: %v\n", err)
			return exitInternal
		}
		return exitOK
	}
	if len(all) == 0 {
		fmt.Fprintln(stdout, "no rules implemented yet")
	}
	for _, r := range all {
		fmt.Fprintf(stdout, "%s  %-7s  %s\n", r.ID, r.Severity, r.Title)
	}
	return exitOK
}
