package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	for _, data := range []string{`null`, `[]`, `{`, `{} `, `{"schema_version":2}`, `{"schema_version":null}`, `{"schema_version":1,"explain":null}`, `{"schema_version":1,"explain":"true"}`, `{"schema_version":1,"allow_destructive":0}`, `{"schema_version":1,"extra":true}`, `{"schema_version":1} {}`} {
		t.Run(data, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err == nil {
				t.Fatal("accepted invalid config")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "config.json")
	file, err := Load(path)
	if err != nil || file.SchemaVersion != 1 || file.Explain != nil || file.AllowDestructive != nil {
		t.Fatalf("missing: %+v, %v", file, err)
	}
	if _, err := Load(filepath.Dir(path)); err == nil {
		t.Fatal("accepted directory")
	}
	if err := os.WriteFile(path, []byte(`{"schema_version":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
}

func TestResolve(t *testing.T) {
	yes, no := true, false
	for _, tt := range []struct {
		name                 string
		file                 File
		env                  string
		explain, destructive bool
		source               string
		bad                  bool
	}{
		{"defaults", File{}, "", true, false, "default", false},
		{"saved", File{Explain: &no, AllowDestructive: &yes}, "", false, true, "file", false},
		{"environment false", File{Explain: &yes, AllowDestructive: &yes}, "0", false, false, "", false},
		{"environment true", File{Explain: &no, AllowDestructive: &no}, "1", true, true, "", false},
		{"invalid", File{}, "true", false, false, "", true},
		{"whitespace", File{}, " 1", false, false, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Resolve(tt.file, func(string) string { return tt.env })
			if tt.bad {
				if err == nil {
					t.Fatal("accepted invalid environment")
				}
				return
			}
			if err != nil || got.Explain.Value != tt.explain || got.AllowDestructive.Value != tt.destructive {
				t.Fatalf("%+v, %v", got, err)
			}
			if tt.source != "" {
				if got.Explain.Source != tt.source || got.AllowDestructive.Source != tt.source {
					t.Fatal(got)
				}
			} else if got.Explain.Source != "PSBOX_EXPLAIN" || got.AllowDestructive.Source != "PSBOX_ALLOW_DESTRUCTIVE" {
				t.Fatal(got)
			}
		})
	}
	if _, err := Resolve(File{}, func(name string) string {
		if name == "PSBOX_ALLOW_DESTRUCTIVE" {
			return "bad"
		}
		return ""
	}); err == nil {
		t.Fatal("accepted invalid destructive override")
	}
}

func TestSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "日本語 space", "config.json")
	yes, no := true, false
	for _, value := range []*bool{&yes, &no} {
		if err := Save(path, File{SchemaVersion: 1, Explain: value}); err != nil {
			t.Fatal(err)
		}
		file, err := Load(path)
		if err != nil || file.Explain == nil || *file.Explain != *value || file.AllowDestructive != nil {
			t.Fatalf("%+v, %v", file, err)
		}
	}
	// A failed replacement must not remove the existing destination.
	target := filepath.Join(t.TempDir(), "config.json")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(target, "original")
	if err := os.WriteFile(sentinel, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Save(target, File{SchemaVersion: 1}); err == nil {
		t.Fatal("replaced directory")
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep" {
		t.Fatalf("original lost: %q, %v", data, err)
	}
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".config-") {
			t.Fatal("temporary file leaked")
		}
	}
	if err := Save(filepath.Join(sentinel, "config.json"), File{SchemaVersion: 1}); err == nil {
		t.Fatal("accepted file as parent")
	}
}

func TestPath(t *testing.T) {
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Skip(err)
	}
	got, err := Path()
	if err != nil || got != filepath.Join(dir, "psbox", "config.json") {
		t.Fatalf("%q, %v", got, err)
	}
}
