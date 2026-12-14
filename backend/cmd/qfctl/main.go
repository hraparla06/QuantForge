package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"time"
)

var uuid = regexp.MustCompile(`^[0-9a-f-]{36}$`)

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: qfctl demo | import FILE | simulate FILE [KEY] | job ID | cancel ID | backtest FILE RULE | research FILE | replay RUN [KEY]")
	}
	switch args[0] {
	case "demo", "import", "backtest", "research":
		commands := map[string][]string{"demo": {"make", "dashboard-data"}, "import": {"build/quantforge-market", "import-csv"}, "backtest": {"build/quantforge-backtest", "run"}, "research": {"build/quantforge-research", "run"}}
		expected := map[string]int{"demo": 1, "import": 2, "research": 2, "backtest": 3}
		if len(args) != expected[args[0]] {
			return errors.New("incorrect command arguments")
		}
		command := commands[args[0]]
		child := exec.Command(command[0], append(command[1:], args[1:]...)...)
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		return child.Run()
	}
	if len(args) < 2 || len(args) > 3 {
		return errors.New("missing or extra command arguments")
	}
	method, path := http.MethodPost, ""
	var body io.Reader
	switch args[0] {
	case "simulate":
		file, err := os.Open(args[1])
		if err != nil {
			return err
		}
		defer file.Close()
		body = file
		path = "/api/v1/simulations"
	case "job", "cancel", "replay":
		if !uuid.MatchString(args[1]) {
			return errors.New("invalid job or run ID")
		}
		switch args[0] {
		case "job":
			method, path = http.MethodGet, "/api/v1/jobs/"+args[1]
		case "cancel":
			path = "/api/v1/jobs/" + args[1] + "/cancel"
		case "replay":
			path = "/api/v1/runs/" + args[1] + "/replay"
		}
	default:
		return errors.New("unknown command")
	}
	if len(args) == 3 && args[0] != "simulate" && args[0] != "replay" {
		return errors.New("unexpected idempotency key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "http://127.0.0.1:8080"+path, body)
	if err != nil {
		return err
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	key := hex.EncodeToString(nonce[:])
	if len(args) == 3 {
		key = args[2]
	}
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if _, err = io.Copy(os.Stdout, io.LimitReader(resp.Body, 4<<20)); err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
