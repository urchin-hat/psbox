package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/urchin-hat/psbox/internal/catalog"
	"github.com/urchin-hat/psbox/internal/config"
	"github.com/urchin-hat/psbox/internal/parser"
	"github.com/urchin-hat/psbox/internal/render"
)

func testPlanDependencies(t *testing.T) planDependencies {
	t.Helper()
	return planDependencies{
		catalog: catalog.Load,
		settings: func() (config.Settings, error) {
			return config.Resolve(config.File{}, func(string) string { return "" })
		},
		translate: func(invocation parser.Invocation) (render.Translation, error) {
			// Deliberately just return data; production does not register this fixture.
			return render.Translation{Source: "'preview only'", InputMode: "none", Caveats: []string{"fixture caveat"}}, nil
		},
	}
}

func decodePlan(t *testing.T, output string) planResult {
	t.Helper()
	if !strings.HasSuffix(output, "\n") || strings.HasPrefix(output, "\ufeff") {
		t.Fatalf("not newline-terminated BOM-free JSON: %q", output)
	}
	decoder := json.NewDecoder(strings.NewReader(output))
	var result planResult
	if err := decoder.Decode(&result); err != nil {
		t.Fatalf("decode: %v: %q", err, output)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		t.Fatalf("extra output: %v: %q", err, output)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(output), &fields); err != nil {
		t.Fatal(err)
	}
	keys := []string{"schema_version", "ok", "command", "args", "powershell", "input_mode", "explain", "risk", "requires_opt_in", "blocked", "caveats", "error"}
	if len(fields) != len(keys) {
		t.Fatalf("unexpected fields: %v", fields)
	}
	for _, key := range keys {
		if _, ok := fields[key]; !ok {
			t.Fatalf("missing %s", key)
		}
	}
	if result.SchemaVersion != 1 || result.Args == nil || result.Caveats == nil {
		t.Fatalf("bad envelope: %+v", result)
	}
	return result
}

func TestPlanJSONSuccess(t *testing.T) {
	deps := testPlanDependencies(t)
	args := []string{"-la", "", "日本語 😀", "a'b", "$HOME", "`n", "line1\r\nline2", `C:\日本語 folder\file.txt`, `\\server\share\a[1]`}
	original := append([]string{}, args...)
	deps.translate = func(invocation parser.Invocation) (render.Translation, error) {
		if !reflect.DeepEqual(invocation.Args, args) {
			t.Fatalf("argv changed: %#v", invocation.Args)
		}
		if len(invocation.Options) != 2 {
			t.Fatalf("cluster not parsed: %+v", invocation.Options)
		}
		return render.Translation{Source: render.StringArray(invocation.Operands), InputMode: "none"}, nil
	}
	var out, err bytes.Buffer
	code := runPlanWith(append([]string{"--json", "--", "ls"}, args...), false, &out, &err, deps)
	got := decodePlan(t, out.String())
	if code != 0 || err.Len() != 0 || !got.OK || got.Blocked || got.Error != nil || got.PowerShell == nil || got.InputMode == nil || *got.InputMode != "none" || got.Explain == nil || !*got.Explain || got.Risk == nil || *got.Risk != catalog.Read || got.RequiresOptIn || got.Command == nil || *got.Command != "ls" {
		t.Fatalf("%d, %q, %+v", code, err.String(), got)
	}
	if !reflect.DeepEqual(got.Args, args) || !reflect.DeepEqual(args, original) {
		t.Fatal("original argv not preserved")
	}
	for _, value := range args[1:] {
		if !strings.Contains(*got.PowerShell, render.Literal(value)) {
			t.Fatalf("source missing literal %q: %s", value, *got.PowerShell)
		}
	}
}

func TestPlanGuard(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(target, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{nil, {"-r"}, {"-f"}, {"-rf"}, {"-fr"}, {"-r", "-f"}} {
		for _, env := range []string{"", "0", "1"} {
			for _, saved := range []bool{false, true} {
				t.Run(fmt.Sprintf("%v/env=%s/saved=%t", flags, env, saved), func(t *testing.T) {
					deps := testPlanDependencies(t)
					deps.settings = func() (config.Settings, error) {
						return config.Resolve(config.File{AllowDestructive: &saved}, func(name string) string {
							if name == "PSBOX_ALLOW_DESTRUCTIVE" {
								return env
							}
							return "0"
						})
					}
					// Even source that would write a file is only displayed, never run.
					marker := filepath.Join(dir, "executed")
					deps.translate = func(parser.Invocation) (render.Translation, error) {
						return render.Translation{Source: "[IO.File]::WriteAllText(" + render.Literal(marker) + ", 'bad')", InputMode: "none"}, nil
					}
					var out, err bytes.Buffer
					args := append([]string{"--json", "rm"}, flags...)
					args = append(args, target)
					code := runPlanWith(args, false, &out, &err, deps)
					got := decodePlan(t, out.String())
					requires := len(flags) > 0
					allowed := saved
					if env != "" {
						allowed = env == "1"
					}
					blocked := requires && !allowed
					wantCode := 0
					if blocked {
						wantCode = 3
					}
					if code != wantCode || err.Len() != 0 || !got.OK || got.Blocked != blocked || got.RequiresOptIn != requires || got.Risk == nil || *got.Risk != catalog.Destructive || got.PowerShell == nil || got.Explain == nil || *got.Explain {
						t.Fatalf("%d %q %+v", code, err.String(), got)
					}
					if blocked {
						if got.Error == nil || got.Error.Code != "destructive_blocked" {
							t.Fatal(got.Error)
						}
					} else if got.Error != nil {
						t.Fatal(got.Error)
					}
					if data, err := os.ReadFile(target); err != nil || string(data) != "keep" {
						t.Fatal("planning changed target")
					}
					if _, err := os.Stat(marker); !os.IsNotExist(err) {
						t.Fatal("planning executed source")
					}
				})
			}
		}
	}
}

func TestPlanJSONErrors(t *testing.T) {
	for _, tt := range []struct {
		name      string
		args      []string
		change    func(*planDependencies)
		code      int
		errorCode string
	}{
		{"missing", []string{"--json"}, nil, 2, "usage"},
		{"delimiter missing", []string{"--json", "--"}, nil, 2, "usage"},
		{"bad CLI before JSON", []string{"--bad", "--json", "ls"}, nil, 2, "usage"},
		{"duplicate JSON", []string{"--json", "--json", "ls"}, nil, 2, "usage"},
		{"help with JSON", []string{"--json", "--help"}, nil, 2, "usage"},
		{"unknown target", []string{"--json", "unknown"}, nil, 2, "usage"},
		{"empty target", []string{"--json", ""}, nil, 2, "usage"},
		{"target help is option", []string{"--json", "ls", "--help"}, nil, 2, "usage"},
		{"JSON after target is option", []string{"--json", "ls", "--json"}, nil, 2, "usage"},
		{"bad count", []string{"--json", "head", "-n", "-1"}, nil, 2, "usage"},
		{"missing count", []string{"--json", "head", "-n"}, nil, 2, "usage"},
		{"invalid type", []string{"--json", "find", "-type", "x"}, nil, 2, "usage"},
		{"unsupported conversion", []string{"--json", "rm", "-rf", "somewhere"}, func(d *planDependencies) { d.translate = render.Render }, 2, "usage"},
		{"config", []string{"--json", "ls"}, func(d *planDependencies) {
			d.settings = func() (config.Settings, error) { return config.Settings{}, errors.New("invalid settings") }
		}, 1, "config"},
		{"catalog", []string{"--json", "ls"}, func(d *planDependencies) {
			d.catalog = func() (catalog.Catalog, error) { return catalog.Catalog{}, errors.New("bad catalog") }
		}, 1, "internal"},
		{"command-specific usage", []string{"--json", "ls"}, func(d *planDependencies) {
			d.translate = func(parser.Invocation) (render.Translation, error) {
				return render.Translation{}, fmt.Errorf("incompatible options: %w", render.ErrUsage)
			}
		}, 2, "usage"},
		{"translation", []string{"--json", "ls"}, func(d *planDependencies) {
			d.translate = func(parser.Invocation) (render.Translation, error) {
				return render.Translation{}, errors.New("broken translation")
			}
		}, 1, "internal"},
		{"invalid input mode", []string{"--json", "ls"}, func(d *planDependencies) {
			d.translate = func(parser.Invocation) (render.Translation, error) {
				return render.Translation{Source: "'x'", InputMode: "unknown"}, nil
			}
		}, 1, "internal"},
		{"empty source", []string{"--json", "ls"}, func(d *planDependencies) {
			d.translate = func(parser.Invocation) (render.Translation, error) { return render.Translation{InputMode: "none"}, nil }
		}, 1, "internal"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			deps := testPlanDependencies(t)
			if tt.change != nil {
				tt.change(&deps)
			}
			var out, err bytes.Buffer
			code := runPlanWith(tt.args, false, &out, &err, deps)
			got := decodePlan(t, out.String())
			if code != tt.code || err.Len() != 0 || got.OK || !got.Blocked || got.PowerShell != nil || got.Error == nil || got.Error.Code != tt.errorCode {
				t.Fatalf("%d %q %+v", code, err.String(), got)
			}
			if tt.errorCode == "config" && got.Explain != nil {
				t.Fatal("unresolved settings must be null")
			}
			if tt.name == "missing" && (got.Command != nil || len(got.Args) != 0 || got.Risk != nil || got.InputMode != nil) {
				t.Fatal(got)
			}
		})
	}
}

func TestPlanTextAndExplain(t *testing.T) {
	for _, detailed := range []bool{false, true} {
		for _, command := range []string{"ls", "head", "which", "rm"} {
			deps := testPlanDependencies(t)
			deps.settings = func() (config.Settings, error) {
				return config.Resolve(config.File{}, func(string) string { return "0" })
			}
			args := []string{command}
			switch command {
			case "rm":
				args = append(args, "-rf", "target")
			case "which":
				args = append(args, "pwsh")
			}
			var out, err bytes.Buffer
			code := runPlanWith(args, detailed, &out, &err, deps)
			wantCode := 0
			if command == "rm" {
				wantCode = 3
			}
			for _, want := range []string{"# -> 'preview only'\n", "Risk:", "Input: none", "Blocked:", "Caveat: fixture caveat"} {
				if !strings.Contains(out.String(), want) {
					t.Fatalf("missing %q: %q", want, out.String())
				}
			}
			if detailed {
				options := "Supported options: -a -l -h"
				switch command {
				case "head":
					options = "Supported options: -n <count>"
				case "which":
					options = "Supported options: none"
				case "rm":
					options = "Supported options: -r -f"
				}
				if !strings.Contains(out.String(), options) {
					t.Fatalf("missing %q: %q", options, out.String())
				}
			} else if strings.Contains(out.String(), "Supported options:") {
				t.Fatal("plan contains explain-only detail")
			}
			if code != wantCode || (command == "rm") != (err.Len() > 0) {
				t.Fatalf("%d %q", code, err.String())
			}
		}
	}
	for _, detailed := range []bool{false, true} {
		deps := testPlanDependencies(t)
		deps.translate = render.Render
		var out, err bytes.Buffer
		if code := runPlanWith([]string{"ls", "-la"}, detailed, &out, &err, deps); code != 0 || err.Len() != 0 || !strings.Contains(out.String(), "Get-ChildItem") {
			t.Fatalf("%d %q %q", code, out.String(), err.String())
		}
	}
}

func TestPlanPrintsCatalogCaveatsOnce(t *testing.T) {
	rules, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	rule, ok := rules.Lookup("ls")
	if !ok {
		t.Fatal("ls rule not found")
	}
	deps := testPlanDependencies(t)
	deps.translate = render.Render
	var out, stderr bytes.Buffer
	if code := runPlanWith([]string{"ls"}, false, &out, &stderr, deps); code != 0 || stderr.Len() != 0 {
		t.Fatalf("%d %q %q", code, out.String(), stderr.String())
	}
	for _, caveat := range rule.Caveats {
		if got := strings.Count(out.String(), "Caveat: "+caveat+"\n"); got != 1 {
			t.Errorf("%q printed %d times in %q", caveat, got, out.String())
		}
	}
}

func TestPlanOptionBoundaries(t *testing.T) {
	for _, tt := range []struct {
		args     []string
		command  string
		operands []string
		options  int
		requires bool
		mode     string
	}{
		{[]string{"--", "rm", "--", "-rf"}, "rm", []string{"-rf"}, 0, false, "none"},
		{[]string{"ls", "-h"}, "ls", []string{}, 1, false, "none"},
		{[]string{"cat", "--", "--json", ""}, "cat", []string{"--json", ""}, 0, false, "none"},
		{[]string{"grep", "pattern"}, "grep", []string{"pattern"}, 0, false, "text"},
	} {
		deps := testPlanDependencies(t)
		deps.translate = func(inv parser.Invocation) (render.Translation, error) {
			if inv.Rule.Name != tt.command || !reflect.DeepEqual(inv.Operands, tt.operands) || len(inv.Options) != tt.options || inv.RequiresOptIn != tt.requires {
				t.Fatalf("%+v", inv)
			}
			return render.Translation{Source: "'fixture'", InputMode: tt.mode}, nil
		}
		var out, err bytes.Buffer
		if code := runPlanWith(append([]string{"--json"}, tt.args...), false, &out, &err, deps); code != 0 || err.Len() != 0 {
			t.Fatalf("%d %q", code, err.String())
		}
		got := decodePlan(t, out.String())
		if got.InputMode == nil || *got.InputMode != tt.mode {
			t.Fatal(got.InputMode)
		}
	}
	for _, args := range [][]string{{"--json", "ls"}, {"--help", "ls"}, {"--", "--json", "ls"}} {
		var out, err bytes.Buffer
		if code := runPlanWith(args, true, &out, &err, testPlanDependencies(t)); code != 2 || out.Len() != 0 || err.Len() == 0 {
			t.Fatalf("%d %q %q", code, out.String(), err.String())
		}
	}
}

func TestPlanOutputFailures(t *testing.T) {
	for _, tt := range []struct {
		args     []string
		detailed bool
	}{
		{[]string{"ls"}, false}, {[]string{"ls"}, true}, {[]string{"--json", "ls"}, false}, {[]string{"--json"}, false}, {[]string{"--help"}, false}, {[]string{"-h"}, true},
	} {
		var err bytes.Buffer
		if code := runPlanWith(tt.args, tt.detailed, failingWriter{}, &err, testPlanDependencies(t)); code != 1 || !strings.Contains(err.String(), "output unavailable") {
			t.Fatalf("%d %q", code, err.String())
		}
	}
	if code := runPlanWith(nil, false, &bytes.Buffer{}, failingWriter{}, testPlanDependencies(t)); code != 1 {
		t.Fatal(code)
	}
}

func isolateUserConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("PSBOX_EXPLAIN", "")
	t.Setenv("PSBOX_ALLOW_DESTRUCTIVE", "")
	path, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPlanRealSettings(t *testing.T) {
	path := isolateUserConfig(t)
	for _, tt := range []struct {
		name, data, env, errorCode string
		wantCode                   int
		explain                    *bool
	}{
		{"missing", "", "", "", 0, new(true)},
		{"saved", "{\"schema_version\":1,\"explain\":false}", "", "", 0, new(false)},
		{"override", "{\"schema_version\":1,\"explain\":false}", "1", "", 0, new(true)},
		{"bad environment", "{\"schema_version\":1}", "false", "config", 1, nil},
		{"bad config", "{", "", "config", 1, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.data != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tt.data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PSBOX_EXPLAIN", tt.env)
			var out, err bytes.Buffer
			code := run([]string{"plan", "--json", "ls"}, &out, &err)
			got := decodePlan(t, out.String())
			if code != tt.wantCode || err.Len() != 0 || (got.Error != nil && got.Error.Code != tt.errorCode) || (tt.errorCode == "" && got.Error != nil) || !reflect.DeepEqual(got.Explain, tt.explain) {
				t.Fatalf("%d %q %+v", code, err.String(), got)
			}
			if tt.data != "" {
				if after, err := os.ReadFile(path); err != nil || string(after) != tt.data {
					t.Fatal("plan changed config")
				}
			}
		})
	}
}

func TestPlanUnsupportedTargets(t *testing.T) {
	isolateUserConfig(t)
	t.Setenv("PSBOX_ALLOW_DESTRUCTIVE", "1")
	target := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(target, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"grep", "pattern"}, {"cat"}, {"head", "-n", "0"}, {"tail", "-f", target}, {"find", "-type", "f"}, {"wc", "-c"}, {"which", "pwsh"}, {"rm", "-rf", target}} {
		var out, err bytes.Buffer
		code := run(append([]string{"plan", "--json"}, args...), &out, &err)
		got := decodePlan(t, out.String())
		if code != 2 || err.Len() != 0 || got.OK || !got.Blocked || got.PowerShell != nil || got.Error == nil || got.Error.Code != "usage" || !strings.Contains(got.Error.Message, "not implemented") {
			t.Fatalf("%v: %d %q %+v", args, code, err.String(), got)
		}
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "keep" {
		t.Fatal("unsupported target executed")
	}
}
