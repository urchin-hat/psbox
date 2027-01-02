package main

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestExecutePowerShellRunsScript(t *testing.T) {
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skip("PowerShell 7.x unavailable")
	}
	var stdout, stderr bytes.Buffer
	if code := executePowerShell("Write-Output 'hello from pwsh'", &stdout, &stderr); code != 0 || strings.TrimSpace(stdout.String()) != "hello from pwsh" || stderr.Len() != 0 {
		t.Fatalf("%d %q %q", code, stdout.String(), stderr.String())
	}
}

func TestExecutePowerShellRequiresPwsh(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := executePowerShell("Write-Output 'unexpected'", &stdout, &stderr); code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "pwsh") {
		t.Fatalf("%d %q %q", code, stdout.String(), stderr.String())
	}
}
