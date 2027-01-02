package render

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/urchin-hat/psbox/internal/catalog"
	"github.com/urchin-hat/psbox/internal/parser"
)

func TestLiteral(t *testing.T) {
	for _, tt := range []struct{ value, source string }{
		{"", "''"}, {"a'b", "'a''b'"}, {"‘’‚‛", "'‘‘’’‚‚‛‛'"},
		{"$HOME `n $(Get-Date); # comment", "'$HOME `n $(Get-Date); # comment'"},
		{"日本語\r\n😀", "'日本語\r\n😀'"},
		{`C:\日本語 folder\a[1].txt`, `'C:\日本語 folder\a[1].txt'`},
		{`\\server\share\a b`, `'\\server\share\a b'`},
	} {
		if got := Literal(tt.value); got != tt.source {
			t.Fatalf("%q: got %q, want %q", tt.value, got, tt.source)
		}
	}
	if got := StringArray(nil); got != "@()" {
		t.Fatal(got)
	}
	if got := StringArray([]string{""}); got != "@('')" {
		t.Fatal(got)
	}
}

func TestRegisteredCommandsRemainUnsupported(t *testing.T) {
	rules, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range rules.Rules {
		if rule.Name == "ls" {
			continue
		}
		if _, err := Render(parser.Invocation{Rule: rule}); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("%s: %v", rule.Name, err)
		}
	}
}

func TestLsRender(t *testing.T) {
	rules, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name      string
		args      []string
		wantForce bool
		wantL     bool
		wantH     bool
		usage     bool
	}{
		{"default", nil, false, false, false, false},
		{"hidden", []string{"-a"}, true, false, false, false},
		{"long", []string{"-l"}, false, true, false, false},
		{"long hidden", []string{"-la"}, true, true, false, false},
		{"human", []string{"-lh"}, false, true, true, false},
		{"human requires long", []string{"-h"}, false, false, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			invocation, err := parser.Parse(rules, "ls", tt.args)
			if err != nil {
				t.Fatal(err)
			}
			translation, err := Render(invocation)
			if tt.usage {
				if !errors.Is(err, ErrUsage) {
					t.Fatalf("got %v, want ErrUsage", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if translation.InputMode != "none" {
				t.Fatalf("input mode: %q", translation.InputMode)
			}
			if strings.Contains(translation.Source, " -Force") != tt.wantForce {
				t.Fatalf("Force mismatch: %s", translation.Source)
			}
			if strings.Contains(translation.Source, "LastWriteTime") != tt.wantL {
				t.Fatalf("long mismatch: %s", translation.Source)
			}
			if strings.Contains(translation.Source, "Format-PsboxHumanSize") != tt.wantH {
				t.Fatalf("human mismatch: %s", translation.Source)
			}
		})
	}
}

func TestLsPowerShellBehavior(t *testing.T) {
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("PowerShell 7.x unavailable; run with mise exec -- go test ./...")
	}
	rules, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	visible := filepath.Join(dir, "visible.txt")
	hidden := filepath.Join(dir, ".hidden")
	subdir := filepath.Join(dir, "日本語 folder")
	if err := os.WriteFile(visible, []byte("0123456789"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hidden, []byte("hidden"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		command := "(Get-Item -LiteralPath " + Literal(hidden) + ").Attributes = (Get-Item -LiteralPath " + Literal(hidden) + ").Attributes -bor [IO.FileAttributes]::Hidden"
		output, err := exec.CommandContext(ctx, pwsh, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", command).CombinedOutput()
		if err != nil {
			t.Fatalf("set hidden attribute: %v\n%s", err, output)
		}
	}

	runLs := func(args []string, operands []string) string {
		t.Helper()
		invocation, err := parser.Parse(rules, "ls", args)
		if err != nil {
			t.Fatal(err)
		}
		invocation.Operands = operands
		translation, err := Render(invocation)
		if err != nil {
			t.Fatal(err)
		}
		script := filepath.Join(dir, "ls-test.ps1")
		source := "$ErrorActionPreference = 'Stop'\n" + translation.Source
		if err := os.WriteFile(script, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, pwsh, "-NoLogo", "-NoProfile", "-NonInteractive", "-File", script).CombinedOutput()
		if err != nil {
			t.Fatalf("ls %v: %v\n%s", args, err, output)
		}
		return string(output)
	}

	defaultOutput := runLs(nil, []string{dir})
	if !strings.Contains(defaultOutput, "visible.txt") || !strings.Contains(defaultOutput, "日本語 folder") {
		t.Fatalf("default output missing entries: %q", defaultOutput)
	}
	if strings.Contains(defaultOutput, ".hidden") {
		t.Fatalf("default output included hidden entry: %q", defaultOutput)
	}
	allOutput := runLs([]string{"-a"}, []string{dir})
	if !strings.Contains(allOutput, ".hidden") {
		t.Fatalf("-a output missing hidden entry: %q", allOutput)
	}
	longOutput := runLs([]string{"-l"}, []string{dir})
	if !strings.Contains(longOutput, "visible.txt") || !strings.Contains(longOutput, "10") {
		t.Fatalf("-l output: %q", longOutput)
	}
	humanOutput := runLs([]string{"-lh"}, []string{dir})
	if !strings.Contains(humanOutput, "10B") {
		t.Fatalf("-lh output missing human-readable size: %q", humanOutput)
	}
	emptyOutput := runLs(nil, []string{subdir})
	if strings.TrimSpace(emptyOutput) != "" {
		t.Fatalf("empty directory output: %q", emptyOutput)
	}
	multipleOutput := runLs(nil, []string{dir, subdir})
	if !strings.Contains(multipleOutput, dir+":") || !strings.Contains(multipleOutput, subdir+":") {
		t.Fatalf("multiple path output: %q", multipleOutput)
	}
}

// Run through PowerShell's parser, not a Go-side unquoting approximation. The
// payload would create a marker if quoting allowed it to become source code.
func TestPowerShellLiteralRoundTrip(t *testing.T) {
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("PowerShell 7.x unavailable; run with mise exec -- go test ./...")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "injection-executed")
	payload := "'; [IO.File]::WriteAllText(" + Literal(marker) + ", 'bad'); #"
	values := []string{"", "a b", "日本語😀", "a'b", "‘’‚‛", "a\"b", "$HOME", "$(throw 'expanded')", "`n`r", "line1\nline2", "line1\r\nline2", `C:\日本語 folder\a[1].txt`, `\\server\share\$dir\a'b`, payload}
	for _, quote := range []string{"‘", "’", "‚", "‛"} {
		values = append(values, quote+"; [IO.File]::WriteAllText("+Literal(marker)+", 'bad'); #")
	}
	for _, input := range [][]string{{}, {""}, values} {
		script := filepath.Join(dir, "roundtrip.ps1")
		source := "$ErrorActionPreference = 'Stop'\nif ($PSVersionTable.PSVersion.Major -ne 7) { throw 'PowerShell 7 required' }\nMicrosoft.PowerShell.Utility\\ConvertTo-Json -Compress -InputObject " + StringArray(input) + "\n"
		if err := os.WriteFile(script, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		output, err := exec.CommandContext(ctx, pwsh, "-NoLogo", "-NoProfile", "-NonInteractive", "-File", script).CombinedOutput()
		if err != nil {
			t.Fatalf("PowerShell: %v\n%s", err, output)
		}
		var got []string
		if err := json.Unmarshal(output, &got); err != nil {
			t.Fatalf("%v: %q", err, output)
		}
		if !reflect.DeepEqual(got, input) {
			t.Fatalf("got %#v, want %#v", got, input)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("injection marker exists or cannot be checked: %v", err)
		}
	}
}
