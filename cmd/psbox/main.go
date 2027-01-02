package main

import (
	"fmt"
	"io"
	"os"
)

// version can be overridden at build time with -ldflags '-X main.version=...'.
var version = "0.0.3"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (len(args) == 1 && isHelpFlag(args[0])) {
		return writeOutput(stdout, stderr, rootHelp)
	}
	switch args[0] {
	case "help":
		if len(args) == 1 {
			return writeOutput(stdout, stderr, rootHelp)
		}
		if len(args) != 2 {
			return usageError(stderr, "usage: psbox help [command]")
		}
		topic := args[1]
		if isHelpFlag(topic) {
			topic = "help"
		}
		if text, ok := helpFor(topic); ok {
			return writeOutput(stdout, stderr, text)
		}
		return usageError(stderr, fmt.Sprintf("psbox: unknown help topic %q", topic))
	case "plan", "explain":
		return runPlan(args[1:], args[0] == "explain", stdout, stderr)
	case "ls":
		return runLs(args[1:], stdout, stderr)
	case "config":
		return runConfig(args[1:], stdout, stderr)
	case "version":
		if len(args) == 2 && isHelpFlag(args[1]) {
			return writeOutput(stdout, stderr, versionHelp)
		}
		if len(args) != 1 {
			return usageError(stderr, "usage: psbox version")
		}
		return writeOutput(stdout, stderr, fmt.Sprintf("psbox %s\n", version))
	default:
		return usageError(stderr, fmt.Sprintf("psbox: unknown command %q\nRun 'psbox help' for usage.", args[0]))
	}
}

func writeOutput(stdout, stderr io.Writer, text string) int {
	if _, err := io.WriteString(stdout, text); err != nil {
		fmt.Fprintf(stderr, "psbox: %v\n", err)
		return 1
	}
	return 0
}

func usageError(stderr io.Writer, message string) int {
	fmt.Fprintln(stderr, message)
	return 2
}
