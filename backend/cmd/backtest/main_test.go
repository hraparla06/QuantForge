package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestPinnedAndFileRunsMatch(t *testing.T) {
	root := t.TempDir()
	file := "../../../testdata/golden/replay.json"
	pin, err := run([]string{"-artifacts", root, "pin", file})
	if err != nil {
		t.Fatal(err)
	}
	hash := pin.(map[string]string)["snapshot"]
	first, err := run([]string{"-artifacts", root, "run", file, "momentum"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := run([]string{"-artifacts", root, "run", "@" + hash, "momentum"})
	if err != nil {
		t.Fatal(err)
	}
	left, _ := json.Marshal(first)
	right, _ := json.Marshal(second)
	if !bytes.Equal(left, right) {
		t.Fatal("pinned run differs from file run")
	}
}
