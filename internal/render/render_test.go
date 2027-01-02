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
		name             string
		args             []string
		wantHiddenFilter bool
		wantL            bool
		wantH            bool
		wantColumnsCall  bool
	}{
		{"default", nil, true, false, false, true},
		{"hidden", []string{"-a"}, false, false, false, true},
		{"long", []string{"-l"}, true, true, false, false},
		{"long hidden", []string{"-la"}, false, true, false, false},
		{"human", []string{"-lh"}, true, true, true, false},
		{"human without long", []string{"-h"}, true, false, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			invocation, err := parser.Parse(rules, "ls", tt.args)
			if err != nil {
				t.Fatal(err)
			}
			translation, err := Render(invocation)
			if err != nil {
				t.Fatal(err)
			}
			if translation.InputMode != "none" {
				t.Fatalf("input mode: %q", translation.InputMode)
			}
			if !strings.Contains(translation.Source, " -Force -ErrorAction Stop") {
				t.Fatalf("Force missing: %s", translation.Source)
			}
			if strings.Contains(translation.Source, "StartsWith('.')") != tt.wantHiddenFilter {
				t.Fatalf("hidden filter mismatch: %s", translation.Source)
			}
			if !strings.Contains(translation.Source, "Console]::IsOutputRedirected") ||
				!strings.Contains(translation.Source, "NO_COLOR") ||
				!strings.Contains(translation.Source, "Format-PsboxName") {
				t.Fatalf("automatic color handling missing: %s", translation.Source)
			}
			if !strings.Contains(translation.Source, "$useColumns = -not [Console]::IsOutputRedirected") ||
				!strings.Contains(translation.Source, "[Console]::WindowWidth") {
				t.Fatalf("terminal layout detection missing: %s", translation.Source)
			}
			if strings.Contains(translation.Source, "Write-PsboxListing -Entries $items") != tt.wantColumnsCall {
				t.Fatalf("column layout call mismatch: %s", translation.Source)
			}
			if strings.Contains(translation.Source, "LastWriteTime.ToString") != tt.wantL {
				t.Fatalf("long mismatch: %s", translation.Source)
			}
			if strings.Contains(translation.Source, "Format-PsboxHumanSize") != tt.wantH {
				t.Fatalf("human mismatch: %s", translation.Source)
			}
		})
	}
}

func TestLsColumnLayoutPowerShellBehavior(t *testing.T) {
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("PowerShell 7.x unavailable; run with mise exec -- go test ./...")
	}
	rules, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	invocation, err := parser.Parse(rules, "ls", nil)
	if err != nil {
		t.Fatal(err)
	}
	invocation.Operands = []string{t.TempDir()}
	translation, err := Render(invocation)
	if err != nil {
		t.Fatal(err)
	}
	source := translation.Source + `
$layoutItems = @(
    [pscustomobject]@{ Name = 'alpha'; LinkType = $null; PSIsContainer = $false; Mode = ''; Extension = '' }
    [pscustomobject]@{ Name = 'b'; LinkType = $null; PSIsContainer = $false; Mode = ''; Extension = '' }
    [pscustomobject]@{ Name = 'c'; LinkType = $null; PSIsContainer = $false; Mode = ''; Extension = '' }
    [pscustomobject]@{ Name = 'd'; LinkType = $null; PSIsContainer = $false; Mode = ''; Extension = '' }
    [pscustomobject]@{ Name = 'e'; LinkType = $null; PSIsContainer = $false; Mode = ''; Extension = '' }
)
[Console]::Out.WriteLine('__columns__')
Write-PsboxListing -Entries $layoutItems -Columns $true -Width 8
[Console]::Out.WriteLine('__single__')
Write-PsboxListing -Entries $layoutItems -Columns $true -Width 7
`
	script := filepath.Join(t.TempDir(), "columns.ps1")
	if err := os.WriteFile(script, []byte("$ErrorActionPreference = 'Stop'\n"+source), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, pwsh, "-NoLogo", "-NoProfile", "-NonInteractive", "-File", script).CombinedOutput()
	if err != nil {
		t.Fatalf("PowerShell: %v\n%s", err, output)
	}
	text := strings.ReplaceAll(string(output), "\r\n", "\n")
	columnsAt := strings.Index(text, "__columns__\n")
	singleAt := strings.Index(text, "__single__\n")
	if columnsAt < 0 || singleAt < 0 || columnsAt >= singleAt {
		t.Fatalf("layout markers missing or out of order: %q", text)
	}
	gotColumns := text[columnsAt+len("__columns__\n") : singleAt]
	if gotColumns != "alpha  d\nb      e\nc\n" {
		t.Fatalf("column layout mismatch: %q", gotColumns)
	}
	if gotSingle := text[singleAt+len("__single__\n"):]; gotSingle != "alpha\nb\nc\nd\ne\n" {
		t.Fatalf("single-column layout mismatch: %q", gotSingle)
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
	hiddenAttribute := filepath.Join(dir, "hidden-attribute.txt")
	subdir := filepath.Join(dir, "日本語 folder")
	for name, contents := range map[string]string{
		"visible.txt":          "0123456789",
		".hidden":              "hidden",
		"hidden-attribute.txt": "hidden attribute",
		"z-sort.txt":           "z",
		"a-sort.txt":           "a",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(subdir, 0700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		command := "$paths = @(" + Literal(hidden) + ", " + Literal(hiddenAttribute) + "); foreach ($path in $paths) { $item = Get-Item -LiteralPath $path; $item.Attributes = $item.Attributes -bor [IO.FileAttributes]::Hidden }"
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
	if strings.Contains(defaultOutput, "\x1b[") {
		t.Fatalf("redirected output contains ANSI colors: %q", defaultOutput)
	}
	if !strings.Contains(defaultOutput, "visible.txt") || !strings.Contains(defaultOutput, "hidden-attribute.txt") || !strings.Contains(defaultOutput, "日本語 folder") {
		t.Fatalf("default output missing entries: %q", defaultOutput)
	}
	if strings.Contains(defaultOutput, ".hidden") {
		t.Fatalf("default output included hidden entry: %q", defaultOutput)
	}
	aIndex := strings.Index(defaultOutput, "a-sort.txt")
	zIndex := strings.Index(defaultOutput, "z-sort.txt")
	if aIndex < 0 || zIndex < 0 || aIndex > zIndex {
		t.Fatalf("directory entries were not sorted by name: %q", defaultOutput)
	}
	allOutput := runLs([]string{"-a"}, []string{dir})
	allOutput = strings.ReplaceAll(allOutput, "\r\n", "\n")
	if !strings.Contains(allOutput, ".\n") || !strings.Contains(allOutput, "..\n") ||
		!strings.Contains(allOutput, ".hidden") || !strings.Contains(allOutput, "hidden-attribute.txt") {
		t.Fatalf("-a output missing hidden entries: %q", allOutput)
	}
	longOutput := runLs([]string{"-l"}, []string{dir})
	if !strings.Contains(longOutput, "visible.txt") || !strings.Contains(longOutput, "10") {
		t.Fatalf("-l output: %q", longOutput)
	}
	humanOutput := runLs([]string{"-lh"}, []string{dir})
	if !strings.Contains(humanOutput, "10B") {
		t.Fatalf("-lh output missing human-readable size: %q", humanOutput)
	}
	longAllOutput := runLs([]string{"-la"}, []string{dir})
	longAllOutput = strings.ReplaceAll(longAllOutput, "\r\n", "\n")
	if !strings.Contains(longAllOutput, " .\n") || !strings.Contains(longAllOutput, " ..\n") {
		t.Fatalf("-la output missing dot entries: %q", longAllOutput)
	}
	emptyOutput := runLs(nil, []string{subdir})
	if strings.TrimSpace(emptyOutput) != "" {
		t.Fatalf("empty directory output: %q", emptyOutput)
	}
	multipleOutput := runLs(nil, []string{dir, subdir})
	if !strings.Contains(multipleOutput, dir+":") || !strings.Contains(multipleOutput, subdir+":") {
		t.Fatalf("multiple path output: %q", multipleOutput)
	}
	fileOutput := runLs(nil, []string{visible})
	if strings.TrimSpace(fileOutput) != "visible.txt" {
		t.Fatalf("file operand should list itself without a heading: %q", fileOutput)
	}
	mixedOutput := runLs(nil, []string{visible, dir})
	if !strings.Contains(mixedOutput, "visible.txt") || !strings.Contains(mixedOutput, dir+":") || strings.Contains(mixedOutput, visible+":") {
		t.Fatalf("mixed file and directory operands were not formatted correctly: %q", mixedOutput)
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
