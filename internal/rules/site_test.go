package rules

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// The published pages must state the catalog's rule count.
func TestPublishedRuleCount(t *testing.T) {
	want := strconv.Itoa(Count()) + " rules"
	for file, line := range map[string]string{
		"../../site/llms.txt":   "- " + want + ":",
		"../../site/index.html": "(" + want + " listed in docs/rules.md)",
		"../../README.md":       "(" + want + " listed in docs/rules.md)",
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), line) {
			t.Errorf("%s does not say %q", file, line)
		}
	}
}
