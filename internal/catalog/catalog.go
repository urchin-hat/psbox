// Package catalog loads the embedded MVP command rules.
package catalog

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

//go:embed rules.json
var rulesJSON []byte

type Risk string

const (
	Read        Risk = "read"
	Destructive Risk = "destructive"
)

type ValueKind string

const (
	Switch ValueKind = ""
	String ValueKind = "string"
	Count  ValueKind = "count"
	Choice ValueKind = "choice"
)

type Catalog struct {
	SchemaVersion int    `json:"schema_version"`
	Rules         []Rule `json:"rules"`
}

type Rule struct {
	Name        string   `json:"name"`
	Cmdlet      string   `json:"cmdlet"`
	Risk        Risk     `json:"risk"`
	MinOperands int      `json:"min_operands"`
	MaxOperands int      `json:"max_operands"` // -1 means no upper limit.
	Flags       []Flag   `json:"flags"`
	Caveats     []string `json:"caveats"`
}

type Flag struct {
	Name          string    `json:"name"`
	Aliases       []string  `json:"aliases,omitempty"`
	Value         ValueKind `json:"value,omitempty"`
	Choices       []string  `json:"choices,omitempty"`
	RequiresOptIn bool      `json:"requires_opt_in,omitempty"`
}

// Load returns an independent catalog, validating the embedded schema and rules.
func Load() (Catalog, error) {
	return decode(rulesJSON)
}

func (c Catalog) Lookup(name string) (Rule, bool) {
	for _, rule := range c.Rules {
		if rule.Name == name {
			return rule, true
		}
	}
	return Rule{}, false
}

func decode(data []byte) (Catalog, error) {
	var c Catalog
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return Catalog{}, fmt.Errorf("decode catalog: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return Catalog{}, fmt.Errorf("catalog must contain a single JSON object")
	}
	if c.SchemaVersion != 1 || len(c.Rules) == 0 {
		return Catalog{}, fmt.Errorf("catalog requires schema_version 1 and command rules")
	}
	seen := make(map[string]bool)
	for _, rule := range c.Rules {
		if rule.Name == "" || seen[rule.Name] {
			return Catalog{}, fmt.Errorf("empty or duplicate command %q", rule.Name)
		}
		seen[rule.Name] = true
		if err := validateRule(rule); err != nil {
			return Catalog{}, fmt.Errorf("catalog %s: %w", rule.Name, err)
		}
	}
	return c, nil
}

func validateRule(rule Rule) error {
	if rule.Cmdlet == "" || (rule.Risk != Read && rule.Risk != Destructive) {
		return fmt.Errorf("cmdlet and known risk are required")
	}
	if rule.MinOperands < 0 || rule.MaxOperands < -1 || (rule.MaxOperands >= 0 && rule.MaxOperands < rule.MinOperands) {
		return fmt.Errorf("invalid operand limits")
	}
	seen := make(map[string]bool)
	for _, flag := range rule.Flags {
		for _, name := range append([]string{flag.Name}, flag.Aliases...) {
			if !validFlagName(name) || seen[name] {
				return fmt.Errorf("invalid or duplicate flag %q", name)
			}
			seen[name] = true
		}
		switch flag.Value {
		case Switch, String, Count:
			if len(flag.Choices) != 0 {
				return fmt.Errorf("%s: choices require a choice value", flag.Name)
			}
		case Choice:
			if len(flag.Choices) == 0 {
				return fmt.Errorf("%s: choices are required", flag.Name)
			}
		default:
			return fmt.Errorf("%s: unknown value kind %q", flag.Name, flag.Value)
		}
		if flag.RequiresOptIn && rule.Risk != Destructive {
			return fmt.Errorf("%s: opt-in requires destructive risk", flag.Name)
		}
	}
	return nil
}

func validFlagName(name string) bool {
	word := strings.TrimPrefix(name, "-")
	if word == name {
		return false
	}
	word = strings.TrimPrefix(word, "-")
	if word == "" || word[0] < 'a' || word[0] > 'z' {
		return false
	}
	for _, char := range word {
		if (char < 'a' || char > 'z') && char != '-' {
			return false
		}
	}
	return true
}
