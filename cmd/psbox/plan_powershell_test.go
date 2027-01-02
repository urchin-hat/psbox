package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/urchin-hat/psbox/internal/render"
)

// Verify the real PowerShell -> native argv -> JSON boundary. No command
// conversion or user operation is executed by this test.
func TestPowerShellPlanArgv(t *testing.T) {
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("PowerShell 7.x unavailable; run with mise exec -- go test ./...")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "psbox")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	buildCtx, cancelBuild := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelBuild()
	if output, err := exec.CommandContext(buildCtx, "go", "build", "-trimpath", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	isolateUserConfig(t)
	marker := filepath.Join(dir, "executed")
	args := []string{"--", "", "space 日本語😀", "a'b", "‘’‚‛", `a"b`, "$HOME", "`n", "line1\nline2", "line1\r\nline2", `C:\日本語 folder\a[1].txt`, `\\server\share\$dir\file`, "'; [IO.File]::WriteAllText(" + render.Literal(marker) + ", 'bad'); #"}
	argv := append([]string{"plan", "--json", "--", "cat"}, args...)
	source := strings.Join([]string{
		"$ErrorActionPreference = 'Stop'",
		"$PSNativeCommandUseErrorActionPreference = $false",
		"$PSNativeCommandArgumentPassing = 'Standard'",
		"$output = & " + render.Literal(binary) + " " + render.StringArray(argv),
		"if ($LASTEXITCODE -ne 2) { throw \"Expected usage error, got $LASTEXITCODE\" }",
		"[Console]::Out.WriteLine([string] $output)",
	}, "\n")
	script := filepath.Join(dir, "argv.ps1")
	if err := os.WriteFile(script, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, pwsh, "-NoLogo", "-NoProfile", "-NonInteractive", "-File", script).CombinedOutput()
	if err != nil {
		t.Fatalf("PowerShell: %v\n%s", err, output)
	}
	got := decodePlan(t, string(output))
	if got.Command == nil || *got.Command != "cat" || !reflect.DeepEqual(got.Args, args) || got.Error == nil || got.Error.Code != "usage" || got.PowerShell != nil || got.OK || !got.Blocked {
		t.Fatalf("argv not preserved: %+v", got)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("payload executed or marker cannot be checked: %v", err)
	}
}
