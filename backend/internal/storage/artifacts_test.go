package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestContentAddressedStore(t *testing.T) {
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.Put([]byte("example"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Put([]byte("example"))
	if err != nil || second != first {
		t.Fatalf("repeated put: %q, %v", second, err)
	}
	if value, err := store.Get(first); err != nil || string(value) != "example" {
		t.Fatalf("get: %q, %v", value, err)
	}
	if _, err := store.Get("../escape"); err == nil {
		t.Fatal("accepted invalid digest")
	}
	if err := os.WriteFile(filepath.Join(root, first), []byte("altered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(first); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("corrupt artifact: %v", err)
	}
	if _, err := store.Put([]byte("example")); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("existing artifact was silently replaced: %v", err)
	}
}
