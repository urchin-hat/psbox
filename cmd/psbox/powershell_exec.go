package main

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
)

type powershellExecutor func(source string, stdout, stderr io.Writer) int

func executePowerShell(source string, stdout, stderr io.Writer) int {
	executable, err := exec.LookPath("pwsh")
	if err != nil {
		fmt.Fprintf(stderr, "psbox: PowerShell 7.x (pwsh) is required: %v\n", err)
		return 1
	}

	script := `$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSVersion -lt [version]'7.6' -or $PSVersionTable.PSVersion -ge [version]'8.0' -or $PSVersionTable.ContainsKey('PSPreReleaseLabel')) {
    throw 'psbox requires stable PowerShell >=7.6 and <8.0.'
}
` + source
	command := exec.Command(executable, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	command.Stdout = stdout
	command.Stderr = stderr
	if err := command.Run(); err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			return exitError.ExitCode()
		}
		fmt.Fprintf(stderr, "psbox: PowerShell execution failed: %v\n", err)
		return 1
	}
	return 0
}
