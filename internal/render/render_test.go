package render

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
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
		if _, err := Render(parser.Invocation{Rule: rule}); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("%s: %v", rule.Name, err)
		}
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
