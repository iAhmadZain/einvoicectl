package main

import (
	"os"
	"strings"
	"testing"

	"github.com/iAhmadZain/einvoicectl/internal/rules"
)

func TestRenderEmpty(t *testing.T) {
	got := render(nil)
	if !strings.HasSuffix(got, "| ID | Title | Family | Profiles | Severity | Reference | Explanation |\n|---|---|---|---|---|---|---|\n") {
		t.Fatalf("empty catalog should render a header-only table:\n%s", got)
	}
}

func TestRenderRowEscapesCells(t *testing.T) {
	got := render([]rules.Rule{{
		ID:          "EINV-S-001",
		Title:       "a | b",
		Family:      "structure",
		Profiles:    []rules.Profile{rules.EN16931, rules.ZATCA},
		Severity:    rules.SeverityError,
		Reference:   "BR-02",
		Explanation: "line one\nline two",
	}})
	want := "| EINV-S-001 | a \\| b | structure | en16931, zatca | error | BR-02 | line one line two |\n"
	if !strings.HasSuffix(got, want) {
		t.Fatalf("got:\n%s\nwant row:\n%s", got, want)
	}
}

// Drift check: the committed table must match the catalog.
func TestDocsAreCurrent(t *testing.T) {
	got, err := os.ReadFile("../../docs/rules.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != render(rules.All()) {
		t.Fatal("docs/rules.md is stale; run: go generate ./...")
	}
}
