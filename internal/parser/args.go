// Package parser interprets argv using the command catalog without executing it.
package parser

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/urchin-hat/psbox/internal/catalog"
)

type Option struct {
	Name  string // Canonical catalog name, even when an alias was supplied.
	Value string // Empty for switches; string options may also be empty.
}

type Invocation struct {
	Rule          catalog.Rule
	Args          []string // Original argv; not expanded, quoted, or normalized.
	Options       []Option
	Operands      []string
	RequiresOptIn bool
}

// Parse expands declared flags and validates values and operand counts.
// It returns no partial invocation on error and never reads the filesystem.
func Parse(rules catalog.Catalog, command string, args []string) (Invocation, error) {
	rule, ok := rules.Lookup(command)
	if !ok {
		return Invocation{}, fmt.Errorf("unknown command %q", command)
	}
	result := Invocation{
		Rule: rule, Args: append([]string{}, args...),
		Options: []Option{}, Operands: []string{},
	}
	flags := make(map[string]catalog.Flag)
	for _, flag := range rule.Flags {
		flags[flag.Name] = flag
		for _, alias := range flag.Aliases {
			flags[alias] = flag
		}
	}
	seen := make(map[string]bool)
	add := func(flag catalog.Flag, value string) error {
		if seen[flag.Name] {
			if flag.Value != catalog.Switch {
				return fmt.Errorf("%s: repeated value option %s", command, flag.Name)
			}
			return nil
		}
		if err := validateValue(flag, value); err != nil {
			return fmt.Errorf("%s: %w", command, err)
		}
		seen[flag.Name] = true
		result.Options = append(result.Options, Option{Name: flag.Name, Value: value})
		result.RequiresOptIn = result.RequiresOptIn || flag.RequiresOptIn
		return nil
	}
	operandsOnly := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if operandsOnly || arg == "-" || !strings.HasPrefix(arg, "-") {
			result.Operands = append(result.Operands, arg)
			continue
		}
		if arg == "--" {
			operandsOnly = true
			continue
		}
		// Exact names take precedence over clusters, including find's -name.
		if flag, found := flags[arg]; found {
			value := ""
			if flag.Value != catalog.Switch {
				i++
				if i == len(args) {
					return Invocation{}, fmt.Errorf("%s: %s requires a value", command, arg)
				}
				value = args[i]
			}
			if err := add(flag, value); err != nil {
				return Invocation{}, err
			}
			continue
		}
		if strings.HasPrefix(arg, "--") {
			name, value, attached := strings.Cut(arg, "=")
			flag, found := flags[name]
			if !attached || !found || flag.Value == catalog.Switch {
				return Invocation{}, fmt.Errorf("%s: unsupported option %q", command, arg)
			}
			if err := add(flag, value); err != nil {
				return Invocation{}, err
			}
			continue
		}
		for j := 1; j < len(arg); j++ {
			name := "-" + arg[j:j+1]
			flag, found := flags[name]
			if !found {
				return Invocation{}, fmt.Errorf("%s: unsupported option %q", command, arg)
			}
			value := ""
			if flag.Value != catalog.Switch {
				value = arg[j+1:]
				if value == "" {
					i++
					if i == len(args) {
						return Invocation{}, fmt.Errorf("%s: %s requires a value", command, name)
					}
					value = args[i]
				}
				j = len(arg) // Remaining characters belong to this value.
			}
			if err := add(flag, value); err != nil {
				return Invocation{}, err
			}
		}
	}
	if count := len(result.Operands); count < rule.MinOperands || (rule.MaxOperands >= 0 && count > rule.MaxOperands) {
		return Invocation{}, fmt.Errorf("%s: invalid operand count %d", command, count)
	}
	return result, nil
}

func validateValue(flag catalog.Flag, value string) error {
	switch flag.Value {
	case catalog.Switch, catalog.String:
		return nil
	case catalog.Count:
		if value == "" || strings.ContainsAny(value, "+- \t\r\n") {
			return fmt.Errorf("%s requires a count from 0 to 2147483647", flag.Name)
		}
		if _, err := strconv.ParseUint(value, 10, 31); err != nil {
			return fmt.Errorf("%s requires a count from 0 to 2147483647", flag.Name)
		}
	case catalog.Choice:
		if !slices.Contains(flag.Choices, value) {
			return fmt.Errorf("%s requires one of %v", flag.Name, flag.Choices)
		}
	default:
		return fmt.Errorf("%s has unsupported value kind %q", flag.Name, flag.Value)
	}
	return nil
}
