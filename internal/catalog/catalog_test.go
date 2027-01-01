package catalog

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestEmbeddedCatalog(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ls", "grep", "cat", "head", "tail", "find", "wc", "which", "rm"}
	var names []string
	for _, rule := range c.Rules {
		names = append(names, rule.Name)
		if len(rule.Caveats) == 0 {
			t.Errorf("%s has no caveats", rule.Name)
		}
		if rule.Name == "rm" {
			if rule.Risk != Destructive || len(rule.Flags) != 2 {
				t.Fatal("rm must be destructive with recursive/force flags")
			}
			for _, flag := range rule.Flags {
				if !flag.RequiresOptIn {
					t.Errorf("rm %s must require opt-in", flag.Name)
				}
			}
		} else if rule.Risk != Read {
			t.Errorf("%s risk = %q, want read", rule.Name, rule.Risk)
		}
	}
	if !slices.Equal(names, want) {
		t.Fatalf("commands = %v, want %v", names, want)
	}
	if _, ok := c.Lookup("export"); ok {
		t.Fatal("optional export must not be implicitly supported")
	}
}

func TestLoadIsIndependent(t *testing.T) {
	first, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	first.Rules[0].Flags[0].Name = "-changed"
	second, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if second.Rules[0].Flags[0].Name != "-a" {
		t.Fatal("changing a loaded catalog changed the embedded rules")
	}
}

func TestInvalidCatalog(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*Catalog)
	}{
		{"version", func(c *Catalog) { c.SchemaVersion = 2 }},
		{"no rules", func(c *Catalog) { c.Rules = nil }},
		{"duplicate command", func(c *Catalog) { c.Rules = append(c.Rules, c.Rules[0]) }},
		{"empty command", func(c *Catalog) { c.Rules[0].Name = "" }},
		{"empty cmdlet", func(c *Catalog) { c.Rules[0].Cmdlet = "" }},
		{"unknown risk", func(c *Catalog) { c.Rules[0].Risk = "unknown" }},
		{"negative minimum", func(c *Catalog) { c.Rules[0].MinOperands = -1 }},
		{"invalid maximum", func(c *Catalog) { c.Rules[0].MaxOperands = -2 }},
		{"inverted limits", func(c *Catalog) { c.Rules[0].MinOperands, c.Rules[0].MaxOperands = 2, 1 }},
		{"duplicate flag", func(c *Catalog) { c.Rules[0].Flags[1].Name = "-a" }},
		{"duplicate alias", func(c *Catalog) { c.Rules[0].Flags[1].Aliases = []string{"-a"} }},
		{"invalid flag", func(c *Catalog) { c.Rules[0].Flags[0].Name = "a" }},
		{"empty flag", func(c *Catalog) { c.Rules[0].Flags[0].Name = "--" }},
		{"value kind", func(c *Catalog) { c.Rules[0].Flags[0].Value = "unknown" }},
		{"missing choices", func(c *Catalog) { c.Rules[0].Flags[0].Value = Choice }},
		{"unexpected choices", func(c *Catalog) { c.Rules[0].Flags[0].Choices = []string{"a"} }},
		{"opt-in read rule", func(c *Catalog) { c.Rules[0].Flags[0].RequiresOptIn = true }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Load()
			if err != nil {
				t.Fatal(err)
			}
			tt.change(&c)
			data, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := decode(data); err == nil {
				t.Fatal("invalid catalog was accepted")
			}
		})
	}
}

func TestMalformedCatalogJSON(t *testing.T) {
	for _, data := range []string{
		`{`,
		`{"schema_version":1,"rules":[],"unexpected":true}`,
		string(rulesJSON) + `{}`,
		string(rulesJSON) + `broken`,
	} {
		if _, err := decode([]byte(data)); err == nil {
			t.Fatalf("accepted malformed or incompatible JSON: %s", data)
		}
	}
}
