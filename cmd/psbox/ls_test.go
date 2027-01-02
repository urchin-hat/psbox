package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/urchin-hat/psbox/internal/config"
	"github.com/urchin-hat/psbox/internal/render"
)

func TestRunLsExecutesPlan(t *testing.T) {
	deps := testPlanDependencies(t)
	var stdout, stderr bytes.Buffer
	var source string
	code := runLsWith([]string{"-la", "日本語 path"}, &stdout, &stderr, deps, func(got string, out, _ io.Writer) int {
		source = got
		_, _ = io.WriteString(out, "entry\n")
		return 0
	})
	if code != 0 || stdout.String() != "entry\n" || stderr.Len() != 0 {
		t.Fatalf("%d %q %q", code, stdout.String(), stderr.String())
	}
	if source != "'preview only'" {
		t.Fatalf("executed source %q", source)
	}
}

func TestRunLsRejectsInvalidArgumentsBeforeExecution(t *testing.T) {
	deps := testPlanDependencies(t)
	deps.translate = render.Render
	for _, args := range [][]string{{"--unsupported"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			executed := false
			code := runLsWith(args, &stdout, &stderr, deps, func(string, io.Writer, io.Writer) int {
				executed = true
				return 0
			})
			if code != 2 || stdout.Len() != 0 || stderr.Len() == 0 || executed {
				t.Fatalf("%d %q %q executed=%t", code, stdout.String(), stderr.String(), executed)
			}
		})
	}
}

func TestRunLsWithPowerShell(t *testing.T) {
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skip("PowerShell 7.x unavailable")
	}
	deps := testPlanDependencies(t)
	deps.translate = render.Render
	explain := true
	deps.settings = func() (config.Settings, error) {
		return config.Resolve(config.File{Explain: &explain}, func(string) string { return "" })
	}

	dir := filepath.Join(t.TempDir(), "space ' $HOME")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"visible.txt", ".hidden"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("entry"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	var stdout, stderr bytes.Buffer
	code := runLsWith([]string{dir}, &stdout, &stderr, deps, executePowerShell)
	if code != 0 || stderr.Len() != 0 || strings.Contains(stdout.String(), ".hidden") {
		t.Fatalf("%d %q %q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "visible.txt") {
		t.Fatalf("output %q does not contain visible entry", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = runLsWith([]string{"-a", dir}, &stdout, &stderr, deps, executePowerShell)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("%d %q %q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), ".hidden") {
		t.Fatalf("output %q does not contain hidden entry", stdout.String())
	}
}

func TestRunLsReportsPowerShellCommandErrors(t *testing.T) {
	if _, err := exec.LookPath("pwsh"); err != nil {
		t.Skip("PowerShell 7.x unavailable")
	}
	deps := testPlanDependencies(t)
	deps.translate = render.Render
	explain := false
	deps.settings = func() (config.Settings, error) {
		return config.Resolve(config.File{Explain: &explain}, func(string) string { return "" })
	}

	var stdout, stderr bytes.Buffer
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	code := runLsWith([]string{missing}, &stdout, &stderr, deps, executePowerShell)
	if code == 0 || stdout.Len() != 0 || stderr.Len() == 0 {
		t.Fatalf("%d %q %q", code, stdout.String(), stderr.String())
	}
}

func TestRunLsReportsExecutionPlanErrors(t *testing.T) {
	deps := testPlanDependencies(t)
	deps.settings = func() (config.Settings, error) {
		return config.Settings{}, errors.New("invalid settings")
	}
	var stdout, stderr bytes.Buffer
	executed := false
	code := runLsWith(nil, &stdout, &stderr, deps, func(string, io.Writer, io.Writer) int {
		executed = true
		return 0
	})
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "invalid settings") || executed {
		t.Fatalf("%d %q %q executed=%t", code, stdout.String(), stderr.String(), executed)
	}
}
