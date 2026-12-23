// Package cliargs splits command-line arguments into positionals and flags.
// Unlike the standard flag package, it accepts flags before, between and after
// positionals.
package cliargs

import (
	"errors"
	"fmt"
	"strings"
)

// Flag kinds for a spec.
const (
	Bool  = "bool"
	Value = "value"
)

// Parse splits args into positionals and flags. spec maps a flag name (without
// dashes) to Bool or Value. It supports "--k v", "--k=v", "--bool" and the "--"
// terminator; "-" is a positional. A set bool flag has the value "true".
// Unknown and repeated flags are errors.
func Parse(args []string, spec map[string]string) (pos []string, flags map[string]string, err error) {
	pos, flags = []string{}, map[string]string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return append(pos, args[i+1:]...), flags, nil
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			pos = append(pos, arg)
			continue
		}

		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		kind, known := spec[name]
		if !strings.HasPrefix(arg, "--") || !known {
			flag, _, _ := strings.Cut(arg, "=")
			return nil, nil, errors.New("unknown flag " + flag)
		}
		if _, seen := flags[name]; seen {
			return nil, nil, fmt.Errorf("flag --%s given more than once", name)
		}

		switch kind {
		case Bool:
			if !hasValue {
				value = "true"
			}
			if value != "true" && value != "false" {
				return nil, nil, fmt.Errorf("flag --%s takes true or false", name)
			}
		default:
			if !hasValue && i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
				value = args[i]
			}
			if value == "" {
				return nil, nil, fmt.Errorf("flag --%s needs a value", name)
			}
		}
		flags[name] = value
	}
	return pos, flags, nil
}
