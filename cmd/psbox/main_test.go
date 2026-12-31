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
		{"version", []string{"version"}, 0, "psbox 0.0.1\n", ""},
		{"missing command", nil, 2, "", "usage: psbox version\n"},
		{"unknown command", []string{"ls"}, 2, "", "usage: psbox version\n"},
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
	var stderr bytes.Buffer
	if code := run([]string{"version"}, failingWriter{}, &stderr); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "output unavailable") {
		t.Fatalf("missing output error: %q", stderr.String())
	}
}
