package compute

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBoundedOutput(t *testing.T) {
	buffer := limitedOutput{remaining: 4}
	if n, err := buffer.Write([]byte("abcd")); n != 4 || err != nil {
		t.Fatalf("initial write: %d %v", n, err)
	}
	if n, err := buffer.Write([]byte("x")); n != 0 || err == nil {
		t.Fatalf("oversized output accepted: %d %v", n, err)
	}
	if !bytes.Equal(buffer.buffer.Bytes(), []byte("abcd")) {
		t.Fatal("capture changed after exceeding limit")
	}
}

func TestResultValidation(t *testing.T) {
	valid := `{"schema_version":1,"rng_version":"philox4x32-10-box-muller-v1","model_version":"gbm-v1","mean_terminal_wealth":1.01,"terminal_variance":0.02,"mean_max_drawdown":0.1,"var":0.1,"es":0.2,"covariance_rank":1,"covariance_residual":0}`
	if err := validateReport([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		`{}`, valid + "{}", strings.Replace(valid, "0.02", "-1", 1),
		strings.Replace(valid, "1.01", "null", 1), strings.Replace(valid, "0.02", "1e1000", 1),
	} {
		if err := validateReport([]byte(invalid)); err == nil {
			t.Fatalf("invalid result accepted: %s", invalid)
		}
	}
}

func TestNativeSimulation(t *testing.T) {
	path := os.Getenv("QF_TEST_ENGINE")
	if path == "" {
		t.Skip("requires built native engine")
	}
	engine, err := OpenEngine(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	input := []byte(`{"schema_version":1,"annual_drift":[0],"annual_covariance":[[0]],"weights":[1],"paths":100,"steps":2,"seed":1}`)
	data, hash, err := engine.Run(context.Background(), input, "")
	if err != nil {
		t.Fatal(err)
	}
	second, identity, err := engine.Run(context.Background(), input, hash)
	if err != nil || identity != hash || !bytes.Equal(data, second) {
		t.Fatalf("replay differs: %q %q %v", data, second, err)
	}
	if _, _, err := engine.Run(context.Background(), input, "different"); !errors.Is(err, ErrEngineMismatch) {
		t.Fatalf("mismatched engine replay: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := engine.Run(ctx, input, ""); err == nil {
		t.Fatal("cancelled subprocess ran")
	}
}

func TestSubprocessOutputIsBounded(t *testing.T) {
	engine := Engine{binary: []byte("#!/bin/sh\nexec /usr/bin/yes \"oversized\"\n"), threads: 1}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if data, _, err := engine.Run(ctx, []byte("{}"), ""); err == nil || len(data) != 0 {
		t.Fatal("oversized child output was published")
	}
}

func TestSubprocessCancellation(t *testing.T) {
	engine := Engine{binary: []byte("#!/bin/sh\nexec /bin/sleep 15\n"), threads: 1}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := engine.Run(ctx, []byte("{}"), ""); err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("subprocess was not stopped: %v", err)
	}
}
