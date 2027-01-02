package main

import (
	"fmt"
	"io"
	"os"

	"github.com/urchin-hat/psbox/internal/config"
)

func runConfig(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && isHelpFlag(args[0]) {
		return writeOutput(stdout, stderr, configHelp)
	}
	if !(len(args) == 1 && args[0] == "list") && !(len(args) == 3 && args[0] == "set" && (args[1] == "explain" || args[1] == "allow-destructive") && (args[2] == "true" || args[2] == "false")) {
		return usageError(stderr, "usage: psbox config list | psbox config set <explain|allow-destructive> <true|false>")
	}
	path, err := config.Path()
	if err != nil {
		return configError(stderr, err)
	}
	return runConfigAt(args, path, os.Getenv, stdout, stderr)
}

func runConfigAt(args []string, path string, getenv func(string) string, stdout, stderr io.Writer) int {
	file, err := config.Load(path)
	if err != nil {
		return configError(stderr, err)
	}
	if args[0] == "set" {
		value := args[2] == "true"
		if args[1] == "explain" {
			file.Explain = &value
		} else {
			file.AllowDestructive = &value
		}
		if err := config.Save(path, file); err != nil {
			return configError(stderr, err)
		}
		return 0
	}
	settings, err := config.Resolve(file, getenv)
	if err != nil {
		return configError(stderr, err)
	}
	return writeOutput(stdout, stderr, fmt.Sprintf("path: %s\nexplain: %t (source: %s)\nallow-destructive: %t (source: %s)\n", path, settings.Explain.Value, settings.Explain.Source, settings.AllowDestructive.Value, settings.AllowDestructive.Source))
}

func configError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "psbox: config: %v\n", err)
	return 1
}
