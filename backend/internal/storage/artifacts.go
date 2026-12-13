package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const MaxArtifact = 4 << 20

var ErrCorrupt = errors.New("corrupt artifact")

type Artifacts struct{ root string }

func Open(root string) (*Artifacts, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	return &Artifacts{root: root}, nil
}

func digest(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func (a *Artifacts) Get(hash string) ([]byte, error) {
	decoded, err := hex.DecodeString(hash)
	if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != hash {
		return nil, ErrCorrupt
	}
	file, err := os.Open(filepath.Join(a.root, hash))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxArtifact+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxArtifact || digest(data) != hash {
		return nil, ErrCorrupt
	}
	return data, nil
}

func (a *Artifacts) Put(data []byte) (string, error) {
	if len(data) > MaxArtifact {
		return "", fmt.Errorf("artifact exceeds %d bytes", MaxArtifact)
	}
	hash := digest(data)
	file, err := os.CreateTemp(a.root, ".staging-")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return "", errors.Join(err, closeErr)
	}
	err = os.Link(file.Name(), filepath.Join(a.root, hash))
	if errors.Is(err, os.ErrExist) {
		_, err = a.Get(hash)
	}
	if err != nil {
		return "", err
	}
	dir, err := os.Open(a.root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	return hash, dir.Sync()
}
