package main

import (
	"fmt"
	"io"
	"os"
)

// version can be overridden at build time with -ldflags '-X main.version=...'.
var version = "0.0.1"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "version" {
		fmt.Fprintln(stderr, "usage: psbox version")
		return 2
	}
	if _, err := fmt.Fprintf(stdout, "psbox %s\n", version); err != nil {
		fmt.Fprintf(stderr, "psbox: %v\n", err)
		return 1
	}
	return 0
}
