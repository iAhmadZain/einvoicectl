// Command einvoicectl pre-checks UBL invoices against a subset of EN 16931 and
// ZATCA rules.
package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
)

// version is set with -ldflags "-X main.version=…" for release builds.
var version = "dev"

// Exit codes.
const (
	exitOK       = 0
	exitFindings = 1
	exitUsage    = 2
	exitInternal = 3
)

func main() {
	os.Exit(guard(os.Stderr, func() int { return run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr) }))
}

// guard turns a panic into exitInternal.
func guard(stderr io.Writer, f func() int) (code int) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(stderr, "einvoicectl: internal error: %v\n", r)
			code = exitInternal
		}
	}()
	return f()
}

// resolveVersion prefers the ldflags value, then the module version recorded by
// "go install module@version".
func resolveVersion(ldflags string, info *debug.BuildInfo) string {
	if ldflags != "dev" {
		return ldflags
	}
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "dev (devel)"
}
