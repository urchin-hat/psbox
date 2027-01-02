// Package config owns user settings and their environment overrides.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type File struct {
	SchemaVersion    int   `json:"schema_version"`
	Explain          *bool `json:"explain,omitempty"`
	AllowDestructive *bool `json:"allow_destructive,omitempty"`
}

type Value struct {
	Value  bool
	Source string
}
type Settings struct{ Explain, AllowDestructive Value }

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "psbox", "config.json"), nil
}

func Load(path string) (File, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return File{SchemaVersion: 1}, nil
	}
	if err != nil {
		return File{}, err
	}
	// Decode fields individually so null cannot silently become a default value.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return File{}, err
	}
	if fields == nil {
		return File{}, fmt.Errorf("config must be an object")
	}
	var result File
	for key, raw := range fields {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return File{}, fmt.Errorf("%s must not be null", key)
		}
		var target any
		switch key {
		case "schema_version":
			target = &result.SchemaVersion
		case "explain":
			target = &result.Explain
		case "allow_destructive":
			target = &result.AllowDestructive
		default:
			return File{}, fmt.Errorf("unknown config key %q", key)
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return File{}, fmt.Errorf("%s: %w", key, err)
		}
	}
	if result.SchemaVersion != 1 {
		return File{}, fmt.Errorf("schema_version must be 1")
	}
	return result, nil
}

func Resolve(file File, getenv func(string) string) (Settings, error) {
	explain, err := resolve(true, file.Explain, "PSBOX_EXPLAIN", getenv)
	if err != nil {
		return Settings{}, err
	}
	destructive, err := resolve(false, file.AllowDestructive, "PSBOX_ALLOW_DESTRUCTIVE", getenv)
	if err != nil {
		return Settings{}, err
	}
	return Settings{explain, destructive}, nil
}

func resolve(fallback bool, saved *bool, name string, getenv func(string) string) (Value, error) {
	value := Value{fallback, "default"}
	if saved != nil {
		value = Value{*saved, "file"}
	}
	switch env := getenv(name); env {
	case "":
		return value, nil
	case "0":
		return Value{false, name}, nil
	case "1":
		return Value{true, name}, nil
	default:
		return Value{}, fmt.Errorf("%s must be 0 or 1", name)
	}
}

func Save(path string, file File) error {
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := io.Copy(temp, bytes.NewReader(append(data, '\n'))); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}
