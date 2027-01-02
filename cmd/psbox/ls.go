package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/urchin-hat/psbox/internal/catalog"
)

func runLs(args []string, stdout, stderr io.Writer) int {
	return runLsWith(args, stdout, stderr, defaultPlanDependencies(), executePowerShell)
}

func runLsWith(args []string, stdout, stderr io.Writer, deps planDependencies, execute powershellExecutor) int {
	if len(args) == 1 && args[0] == "--help" {
		return writeOutput(stdout, stderr, lsHelp)
	}

	command := "ls"
	result := planResult{
		SchemaVersion: 1,
		Command:       &command,
		Args:          append([]string{}, args...),
		Blocked:       true,
		Caveats:       []string{},
	}
	result = buildPlan(result, deps)
	if result.Error != nil {
		return writePlan(result, false, false, stdout, stderr)
	}
	if !result.OK || result.Blocked || result.PowerShell == nil ||
		result.InputMode == nil || *result.InputMode != "none" ||
		result.Risk == nil || *result.Risk != catalog.Read ||
		result.RequiresOptIn || result.Explain == nil {
		result.fail("internal", errors.New("invalid execution plan"))
		return writePlan(result, false, false, stdout, stderr)
	}
	if *result.Explain {
		if _, err := fmt.Fprintf(stderr, "# -> %s\n", *result.PowerShell); err != nil {
			return 1
		}
	}
	return execute(*result.PowerShell, stdout, stderr)
}
