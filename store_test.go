package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenStoreWithoutAFileCreatesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "data.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Path() != path {
		t.Fatalf("path = %s", s.Path())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("opening must not create the file")
	}
}

func TestOpenStoreRefusesACorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt file must be refused, not silently replaced by an empty register")
	}
}

func TestOpenStoreAcceptsAnEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Fatal(err)
	}
}
