package parser

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/urchin-hat/psbox/internal/catalog"
)

func loadCatalog(t testing.TB) catalog.Catalog {
	t.Helper()
	rules, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestParse(t *testing.T) {
	rules := loadCatalog(t)
	for _, tt := range []struct {
		name     string
		command  string
		args     []string
		options  []Option
		operands []string
		optIn    bool
	}{
		{"ls default", "ls", nil, nil, nil, false},
		{"combined ls", "ls", []string{"-la", "."}, []Option{{"-l", ""}, {"-a", ""}}, []string{"."}, false},
		{"human size", "ls", []string{"-lh"}, []Option{{"-l", ""}, {"-h", ""}}, nil, false},
		{"flags after path", "ls", []string{"a", "-a", "b"}, []Option{{"-a", ""}}, []string{"a", "b"}, false},
		{"repeat switch", "ls", []string{"-aaa", "-a"}, []Option{{"-a", ""}}, nil, false},
		{"grep flags", "grep", []string{"-invr", "pattern", "file"}, []Option{{"-i", ""}, {"-n", ""}, {"-v", ""}, {"-r", ""}}, []string{"pattern", "file"}, false},
		{"empty pattern", "grep", []string{""}, nil, []string{""}, false},
		{"literal pattern", "grep", []string{"--", "-pattern", "file"}, nil, []string{"-pattern", "file"}, false},
		{"cat pipeline", "cat", []string{"-n"}, []Option{{"-n", ""}}, nil, false},
		{"cat files", "cat", []string{"a", "b"}, nil, []string{"a", "b"}, false},
		{"head count", "head", []string{"-n", "5", "file"}, []Option{{"-n", "5"}}, []string{"file"}, false},
		{"attached count", "head", []string{"-n5"}, []Option{{"-n", "5"}}, nil, false},
		{"zero count", "head", []string{"-n", "0"}, []Option{{"-n", "0"}}, nil, false},
		{"max count", "head", []string{"-n2147483647"}, []Option{{"-n", "2147483647"}}, nil, false},
		{"tail cluster", "tail", []string{"-fn5", "file"}, []Option{{"-f", ""}, {"-n", "5"}}, []string{"file"}, false},
		{"tail separated cluster value", "tail", []string{"-fn", "5", "file"}, []Option{{"-f", ""}, {"-n", "5"}}, []string{"file"}, false},
		{"find named options", "find", []string{".", "-name", "*.go", "-type", "f"}, []Option{{"-name", "*.go"}, {"-type", "f"}}, []string{"."}, false},
		{"find directories", "find", []string{"-type", "d"}, []Option{{"-type", "d"}}, nil, false},
		{"empty string option", "find", []string{"-name", ""}, []Option{{"-name", ""}}, nil, false},
		{"dash string value", "find", []string{"-name", "-draft*"}, []Option{{"-name", "-draft*"}}, nil, false},
		{"wc combined", "wc", []string{"-lwc"}, []Option{{"-l", ""}, {"-w", ""}, {"-c", ""}}, nil, false},
		{"which multiple", "which", []string{"go", "pwsh"}, nil, []string{"go", "pwsh"}, false},
		{"rm plain", "rm", []string{"file"}, nil, []string{"file"}, false},
		{"rm recursive", "rm", []string{"-r", "dir"}, []Option{{"-r", ""}}, []string{"dir"}, true},
		{"rm force", "rm", []string{"-f", "file"}, []Option{{"-f", ""}}, []string{"file"}, true},
		{"rm combined", "rm", []string{"-rf", "dir"}, []Option{{"-r", ""}, {"-f", ""}}, []string{"dir"}, true},
		{"rm reversed", "rm", []string{"-fr", "dir"}, []Option{{"-f", ""}, {"-r", ""}}, []string{"dir"}, true},
		{"rm literal flags", "rm", []string{"--", "-rf", "--", ""}, nil, []string{"-rf", "--", ""}, false},
		{"dash operand", "cat", []string{"-"}, nil, []string{"-"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(rules, tt.command, tt.args)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Options, tt.options) || !slices.Equal(got.Operands, tt.operands) || got.RequiresOptIn != tt.optIn {
				t.Fatalf("got options %v, operands %q, opt-in %v", got.Options, got.Operands, got.RequiresOptIn)
			}
			if !slices.Equal(got.Args, tt.args) || got.Rule.Name != tt.command {
				t.Fatal("original command and arguments were not preserved")
			}
			if tt.command == "rm" && got.Rule.Risk != catalog.Destructive {
				t.Fatal("all rm invocations must remain destructive, even without opt-in flags")
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	rules := loadCatalog(t)
	for _, tt := range []struct {
		name    string
		command string
		args    []string
	}{
		{"unknown command", "export", []string{"A=B"}},
		{"empty command", "", nil},
		{"unknown flag", "ls", []string{"-z"}},
		{"unknown cluster flag", "ls", []string{"-laz"}},
		{"unknown long flag", "ls", []string{"--all"}},
		{"unknown long value", "head", []string{"--lines=5"}},
		{"missing count", "head", []string{"-n"}},
		{"missing cluster count", "tail", []string{"-fn"}},
		{"negative count", "head", []string{"-n", "-1"}},
		{"attached negative count", "head", []string{"-n-1"}},
		{"plus count", "head", []string{"-n+1"}},
		{"empty count", "head", []string{"-n", ""}},
		{"overflow count", "head", []string{"-n2147483648"}},
		{"float count", "head", []string{"-n1.5"}},
		{"unicode digits", "head", []string{"-n１２"}},
		{"space count", "head", []string{"-n", " 5"}},
		{"count equals not supported", "head", []string{"-n=5"}},
		{"repeated count", "head", []string{"-n5", "-n6"}},
		{"missing find value", "find", []string{"-name"}},
		{"invalid find type", "find", []string{"-type", "x"}},
		{"empty find type", "find", []string{"-type", ""}},
		{"repeated find option", "find", []string{"-type", "f", "-type", "d"}},
		{"unknown find predicate", "find", []string{"-delete"}},
		{"too many find roots", "find", []string{"a", "b"}},
		{"too many head files", "head", []string{"a", "b"}},
		{"too many tail files", "tail", []string{"a", "b"}},
		{"grep missing pattern", "grep", nil},
		{"which missing name", "which", nil},
		{"which no flags", "which", []string{"-a", "go"}},
		{"rm missing path", "rm", []string{"-rf"}},
		{"negative operand needs terminator", "rm", []string{"-1"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(rules, tt.command, tt.args)
			if err == nil {
				t.Fatal("expected usage error")
			}
			if !reflect.DeepEqual(got, Invocation{}) {
				t.Fatal("error returned a partial invocation")
			}
		})
	}
}

func TestDeclaredLongOptions(t *testing.T) {
	// Test the generic syntax without silently adding long aliases to the MVP.
	rules := catalog.Catalog{Rules: []catalog.Rule{{
		Name: "sample", MaxOperands: -1,
		Flags: []catalog.Flag{
			{Name: "--count", Aliases: []string{"-n"}, Value: catalog.Count},
			{Name: "--pattern", Value: catalog.String},
			{Name: "--all", Aliases: []string{"-a"}},
		},
	}}}
	for _, args := range [][]string{{"--count=5"}, {"--count", "5"}, {"-n5"}} {
		got, err := Parse(rules, "sample", args)
		if err != nil || !slices.Equal(got.Options, []Option{{"--count", "5"}}) {
			t.Fatalf("%q: got %v, %v", args, got.Options, err)
		}
	}
	for _, value := range []string{"", "a=b", "-literal"} {
		got, err := Parse(rules, "sample", []string{"--pattern=" + value})
		if err != nil || got.Options[0].Value != value {
			t.Fatalf("long value %q was changed or rejected: %v", value, err)
		}
	}
	for _, args := range [][]string{{"--all=true"}, {"--missing=5"}, {"--count="}, {"-n5", "--count=6"}} {
		if _, err := Parse(rules, "sample", args); err == nil {
			t.Fatalf("accepted invalid long option: %q", args)
		}
	}
}

func TestLiteralArguments(t *testing.T) {
	args := []string{`C:\Program Files\psbox\`, `\\server\share\日本語`, `O'Brien`, `$HOME`, "`quoted`", "a;b", "line\nbreak", "", "two words"}
	original := slices.Clone(args)
	got, err := Parse(loadCatalog(t), "cat", args)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(args, original) || !slices.Equal(got.Operands, original) || !slices.Equal(got.Args, original) {
		t.Fatal("literal arguments were split, expanded, normalized, or mutated")
	}
	args[0] = "changed"
	if !slices.Equal(got.Args, original) || !slices.Equal(got.Operands, original) {
		t.Fatal("parsed arguments still alias the caller's argument slice")
	}
}

func FuzzParse(f *testing.F) {
	rules := loadCatalog(f)
	for _, seed := range []struct{ command, args string }{
		{"ls", "-la\x00."}, {"rm", "-rf\x00dir"}, {"find", "-name\x00*.go"},
		{"head", "-n\x00-1"}, {"cat", "--\x00日本語\x00$HOME"},
	} {
		f.Add(seed.command, seed.args)
	}
	f.Fuzz(func(t *testing.T, command, input string) {
		args := strings.Split(input, "\x00")
		original := slices.Clone(args)
		got, err := Parse(rules, command, args)
		if !slices.Equal(args, original) {
			t.Fatal("parser mutated argv")
		}
		if err == nil && !slices.Equal(got.Args, original) {
			t.Fatal("parser lost original argv")
		}
		if err != nil && !reflect.DeepEqual(got, Invocation{}) {
			t.Fatal("failed parse returned a partial invocation")
		}
	})
}
