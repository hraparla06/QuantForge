package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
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

func TestMaintenanceLockAndPrune(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := store.LockRuntime(false)
	if err != nil {
		t.Fatal(err)
	}
	if maintenance, err := store.LockRuntime(true); err == nil {
		maintenance.Close()
		t.Fatal("maintenance overlapped a runtime")
	}
	runtime.Close()
	maintenance, err := store.LockRuntime(true)
	if err != nil {
		t.Fatal(err)
	}
	defer maintenance.Close()
	kept, err := store.Put([]byte("keep"))
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := store.Put([]byte("orphan"))
	if err != nil {
		t.Fatal(err)
	}
	matched, err := store.Prune(map[string]bool{kept: true}, time.Now().Add(time.Second), true)
	if err != nil || len(matched) != 1 || matched[0] != orphan {
		t.Fatalf("unexpected prune result: %v %v", matched, err)
	}
	if _, err := store.Get(kept); err != nil {
		t.Fatal(err)
	}
}
