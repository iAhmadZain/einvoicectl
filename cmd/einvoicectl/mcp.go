package main

import (
	"context"
	"fmt"
	"io"
	"runtime/debug"

	"github.com/iAhmadZain/einvoicectl/internal/cliargs"
	"github.com/iAhmadZain/einvoicectl/internal/mcp"
)

// runMCP serves MCP until the client closes stdin. Errors go to stderr: stdout
// belongs to the protocol.
func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		fmt.Fprintf(stderr, "einvoicectl: mcp: %s\n", printable(err.Error()))
		return exitUsage
	}
	flags, ok := parseFlags("mcp", args, map[string]string{"allow-dir": cliargs.Value}, stderr)
	if !ok {
		return exitUsage
	}
	dir, set := flags["allow-dir"]
	if set && dir == "" {
		return fail(fmt.Errorf("--allow-dir needs a directory"))
	}
	info, _ := debug.ReadBuildInfo()
	opts := mcp.Options{Version: resolveVersion(version, info), AllowDir: dir, Log: stderr}
	if err := mcp.Serve(context.Background(), opts, stdin, stdout); err != nil {
		return fail(err)
	}
	return exitOK
}
