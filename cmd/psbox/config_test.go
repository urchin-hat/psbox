package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings", "config.json")
	env := func(string) string { return "" }
	invoke := func(args []string, getenv func(string) string) (int, string, string) {
		t.Helper()
		var out, err bytes.Buffer
		code := runConfigAt(args, path, getenv, &out, &err)
		return code, out.String(), err.String()
	}
	if code, out, err := invoke([]string{"list"}, env); code != 0 || err != "" || !strings.Contains(out, "explain: true (source: default)") || !strings.Contains(out, "allow-destructive: false (source: default)") || !strings.Contains(out, path) {
		t.Fatalf("%d %q %q", code, out, err)
	}
	for _, key := range []string{"explain", "allow-destructive"} {
		for _, value := range []string{"true", "false"} {
			if code, out, err := invoke([]string{"set", key, value}, func(string) string { return "bad" }); code != 0 || out != "" || err != "" {
				t.Fatalf("%d %q %q", code, out, err)
			}
			if code, out, err := invoke([]string{"list"}, env); code != 0 || err != "" || !strings.Contains(out, key+": "+value+" (source: file)") {
				t.Fatalf("%d %q %q", code, out, err)
			}
		}
	}
	if code, out, err := invoke([]string{"list"}, func(string) string { return "1" }); code != 0 || err != "" || !strings.Contains(out, "true (source: PSBOX_EXPLAIN)") || !strings.Contains(out, "true (source: PSBOX_ALLOW_DESTRUCTIVE)") {
		t.Fatalf("%d %q %q", code, out, err)
	}
	if code, out, err := invoke([]string{"list"}, func(string) string { return "bad" }); code != 1 || out != "" || err == "" {
		t.Fatalf("%d %q %q", code, out, err)
	}
	original := []byte(`{"schema_version":99}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if code, out, err := invoke([]string{"set", "explain", "true"}, env); code != 1 || out != "" || err == "" {
		t.Fatalf("%d %q %q", code, out, err)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, original) {
		t.Fatal("corrupt settings overwritten")
	}
}

func TestConfigUsageAndHelp(t *testing.T) {
	for _, args := range [][]string{{"config"}, {"config", "set"}, {"config", "list", "extra"}, {"config", "set", "unknown", "true"}, {"config", "set", "explain", "1"}, {"config", "set", "explain", "TRUE"}, {"config", "--help", "extra"}} {
		var out, err bytes.Buffer
		if code := run(args, &out, &err); code != 2 || out.Len() != 0 || err.Len() == 0 {
			t.Fatalf("%q: %d %q %q", args, code, out.String(), err.String())
		}
	}
	for _, args := range [][]string{{"help", "config"}, {"config", "--help"}, {"config", "-h"}} {
		var out, err bytes.Buffer
		if code := run(args, &out, &err); code != 0 || err.Len() != 0 || out.String() != configHelp {
			t.Fatalf("%q: %d %q %q", args, code, out.String(), err.String())
		}
	}
	path := filepath.Join(t.TempDir(), "config.json")
	var err bytes.Buffer
	if code := runConfigAt([]string{"list"}, path, func(string) string { return "" }, failingWriter{}, &err); code != 1 {
		t.Fatal(code)
	}
	if e := os.Mkdir(path, 0700); e != nil {
		t.Fatal(e)
	}
	if code := runConfigAt([]string{"set", "explain", "true"}, path, func(string) string { return "" }, &bytes.Buffer{}, &err); code != 1 {
		t.Fatal(code)
	}
}

func TestConfigUserDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("PSBOX_EXPLAIN", "")
	t.Setenv("PSBOX_ALLOW_DESTRUCTIVE", "0")
	var out, err bytes.Buffer
	if code := run([]string{"config", "set", "allow-destructive", "true"}, &out, &err); code != 0 || out.Len() != 0 || err.Len() != 0 {
		t.Fatalf("%d %q %q", code, out.String(), err.String())
	}
	if code := run([]string{"config", "list"}, &out, &err); code != 0 || err.Len() != 0 || !strings.Contains(out.String(), "allow-destructive: false (source: PSBOX_ALLOW_DESTRUCTIVE)") || !strings.Contains(out.String(), dir) {
		t.Fatalf("%d %q %q", code, out.String(), err.String())
	}
	t.Setenv("PSBOX_ALLOW_DESTRUCTIVE", "")
	out.Reset()
	if code := run([]string{"config", "list"}, &out, &err); code != 0 || !strings.Contains(out.String(), "allow-destructive: true (source: file)") {
		t.Fatalf("%d %q %q", code, out.String(), err.String())
	}
}
