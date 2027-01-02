package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		code int
		out  string
		err  string
	}{
		{"version", []string{"version"}, 0, "psbox 0.0.3\n", ""},
		{"unknown command", []string{"unknown"}, 2, "", "psbox: unknown command \"unknown\"\nRun 'psbox help' for usage.\n"},
		{"extra argument", []string{"version", "extra"}, 2, "", "usage: psbox version\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)
			if code != tt.code || stdout.String() != tt.out || stderr.String() != tt.err {
				t.Fatalf("got (%d, %q, %q), want (%d, %q, %q)", code, stdout.String(), stderr.String(), tt.code, tt.out, tt.err)
			}
		})
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("output unavailable")
}

func TestOutputFailure(t *testing.T) {
	for _, args := range [][]string{{"version"}, nil, {"help"}, {"help", "version"}, {"version", "--help"}, {"ls", "--help"}} {
		var stderr bytes.Buffer
		if code := run(args, failingWriter{}, &stderr); code != 1 {
			t.Fatalf("%q: exit code = %d, want 1", args, code)
		}
		if !strings.Contains(stderr.String(), "output unavailable") {
			t.Fatalf("%q: missing output error: %q", args, stderr.String())
		}
	}
}

func TestRootHelp(t *testing.T) {
	var baseline string
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
			t.Fatalf("%q: code %d, stderr %q", args, code, stderr.String())
		}
		text := stdout.String()
		for _, want := range []string{"Usage:", "help [command]", "ls", "version", "not implemented yet"} {
			if !strings.Contains(text, want) {
				t.Fatalf("%q: help is missing %q", args, want)
			}
		}
		for _, command := range []string{"init", "doctor", "rm"} {
			if strings.Contains(text, "\n  "+command+" ") {
				t.Fatalf("help advertises unimplemented command %s", command)
			}
		}
		if baseline == "" {
			baseline = text
		} else if text != baseline {
			t.Fatalf("%q: root help differs from no-argument invocation", args)
		}
	}
}

func TestCommandHelp(t *testing.T) {
	for _, tt := range []struct {
		args  []string
		usage string
	}{
		{[]string{"help", "ls"}, "Usage: psbox ls [options] [path...]"},
		{[]string{"ls", "--help"}, "Usage: psbox ls [options] [path...]"},
		{[]string{"help", "plan"}, "Usage: psbox plan [--json] [--] <command> [args...]"},
		{[]string{"plan", "-h"}, "Usage: psbox plan [--json] [--] <command> [args...]"},
		{[]string{"help", "explain"}, "Usage: psbox explain [--] <command> [args...]"},
		{[]string{"explain", "--help"}, "Usage: psbox explain [--] <command> [args...]"},
		{[]string{"help", "version"}, "Usage: psbox version"},
		{[]string{"version", "--help"}, "Usage: psbox version"},
		{[]string{"version", "-h"}, "Usage: psbox version"},
		{[]string{"help", "help"}, "Usage: psbox help [command]"},
		{[]string{"help", "--help"}, "Usage: psbox help [command]"},
		{[]string{"help", "-h"}, "Usage: psbox help [command]"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(tt.args, &stdout, &stderr)
		if code != 0 || stderr.Len() != 0 || !strings.HasPrefix(stdout.String(), tt.usage+"\n") {
			t.Fatalf("%q: code %d, stdout %q, stderr %q", tt.args, code, stdout.String(), stderr.String())
		}
	}
}

func TestInvalidHelp(t *testing.T) {
	isolateUserConfig(t)
	for _, args := range [][]string{
		{"help", "unknown"}, {"help", ""},
		{"help", "version", "extra"}, {"help", "--help", "extra"},
		{"--help", "version"}, {"-h", "extra"}, {"--unknown"},
		{"version", "extra", "--help"}, {"version", "help"},
		{"ls", "-h"}, {"plan", "ls", "-h"},
	} {
		var stdout, stderr bytes.Buffer
		code := run(args, &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Fatalf("%q: code %d, stdout %q, stderr %q", args, code, stdout.String(), stderr.String())
		}
	}
}
