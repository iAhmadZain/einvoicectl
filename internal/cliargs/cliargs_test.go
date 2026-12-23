package cliargs

import (
	"reflect"
	"strings"
	"testing"
)

var spec = map[string]string{"format": Value, "profile": Value, "json": Bool}

func TestParse(t *testing.T) {
	cases := []struct {
		args  string
		pos   []string
		flags map[string]string
	}{
		// README command forms.
		{"check invoice.xml --format json", []string{"check", "invoice.xml"}, map[string]string{"format": "json"}},
		{"check --format json invoice.xml", []string{"check", "invoice.xml"}, map[string]string{"format": "json"}},
		{"check - --format json --profile zatca", []string{"check", "-"}, map[string]string{"format": "json", "profile": "zatca"}},
		{"qr decode AAAA --format json", []string{"qr", "decode", "AAAA"}, map[string]string{"format": "json"}},

		{"--format json check invoice.xml", []string{"check", "invoice.xml"}, map[string]string{"format": "json"}},
		{"check invoice.xml --format=json", []string{"check", "invoice.xml"}, map[string]string{"format": "json"}},
		{"rules --json", []string{"rules"}, map[string]string{"json": "true"}},
		{"--json rules", []string{"rules"}, map[string]string{"json": "true"}},
		{"rules --json=false", []string{"rules"}, map[string]string{"json": "false"}},
		{"--json a b", []string{"a", "b"}, map[string]string{"json": "true"}},
		{"check -- --format json", []string{"check", "--format", "json"}, map[string]string{}},
		{"--format json -- -x --", []string{"-x", "--"}, map[string]string{"format": "json"}},
		{"check --format -", []string{"check"}, map[string]string{"format": "-"}},
		{"", []string{}, map[string]string{}},
	}
	for _, c := range cases {
		t.Run(c.args, func(t *testing.T) {
			pos, flags, err := Parse(strings.Fields(c.args), spec)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(pos, c.pos) || !reflect.DeepEqual(flags, c.flags) {
				t.Fatalf("got %q %v, want %q %v", pos, flags, c.pos, c.flags)
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct{ args, want string }{
		{"check invoice.xml --format", "--format needs a value"},
		{"check --format --json", "--format needs a value"},
		{"check --format -- x", "--format needs a value"},
		{"check --format= x", "--format needs a value"},
		{"check --nope", "unknown flag --nope"},
		{"check --nope=1", "unknown flag --nope"},
		{"check -f json", "unknown flag -f"},
		{"rules --json=yes", "--json takes true or false"},
		{"check --format json --format text", "--format given more than once"},
	}
	for _, c := range cases {
		t.Run(c.args, func(t *testing.T) {
			_, _, err := Parse(strings.Fields(c.args), spec)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
			}
		})
	}
}
