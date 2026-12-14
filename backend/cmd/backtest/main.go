package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"os"
	"strings"

	"github.com/hraparla06/QuantForge/backend/internal/replay"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
	"github.com/hraparla06/QuantForge/backend/internal/strategies"
)

func dataset(input string, artifacts *storage.Artifacts) (replay.Dataset, error) {
	var raw []byte
	var err error
	if strings.HasPrefix(input, "@") {
		raw, err = artifacts.Get(input[1:])
	} else {
		file, openErr := os.Open(input)
		if openErr != nil {
			return replay.Dataset{}, openErr
		}
		defer file.Close()
		raw, err = io.ReadAll(io.LimitReader(file, storage.MaxArtifact+1))
	}
	if err != nil {
		return replay.Dataset{}, err
	}
	if len(raw) > storage.MaxArtifact {
		return replay.Dataset{}, errors.New("dataset exceeds artifact limit")
	}
	var result replay.Dataset
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return replay.Dataset{}, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return replay.Dataset{}, errors.New("unexpected data after dataset")
	}
	return result, nil
}

func run(args []string) (any, error) {
	flags := flag.NewFlagSet("backtest", flag.ContinueOnError)
	root := flags.String("artifacts", "build/backtests", "snapshot artifact root")
	initial := flags.Int64("cash", 100000, "initial cash in USD cents")
	fee := flags.Int64("fee", 10, "fee per fill in cents")
	slippage := flags.Int64("slippage", 10, "adverse slippage in basis points")
	participation := flags.Int64("participation", 1000, "prior-volume participation limit in basis points (0 disables)")
	lookback := flags.Int("lookback", 3, "momentum lookback in available sessions")
	top := flags.Int("top", 1, "factor selection count")
	every := flags.Int("every", 2, "rebalance every N decision sessions")
	train := flags.Int("train", 4, "training sessions")
	validation := flags.Int("validation", 3, "validation sessions")
	holdout := flags.Int("holdout", 3, "holdout sessions")
	step := flags.Int("step", 3, "walk-forward step")
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	args = flags.Args()
	if len(args) < 2 {
		return nil, errors.New("expected pin DATASET, run DATASET STRATEGY, or walk DATASET")
	}
	artifacts, err := storage.Open(*root)
	if err != nil {
		return nil, err
	}
	data, err := dataset(args[1], artifacts)
	if err != nil {
		return nil, err
	}
	config := replay.Config{InitialCash: *initial, FeeCents: *fee, SlippageBPS: *slippage, ParticipationBPS: *participation}
	switch {
	case args[0] == "pin" && len(args) == 2:
		if err := replay.Validate(data, config); err != nil {
			return nil, err
		}
		canonical, err := strategies.Canonical(data)
		if err != nil {
			return nil, err
		}
		hash, err := artifacts.Put(canonical)
		return map[string]string{"snapshot": hash}, err
	case args[0] == "run" && len(args) == 3:
		spec := strategies.Spec{Name: args[2], Every: *every}
		if args[2] == "momentum" {
			spec.Lookback, spec.Top = *lookback, *top
		}
		if args[2] == "value-quality" {
			spec.Top = *top
		}
		if args[2] == "buy-hold" {
			spec.Every = 1
		}
		return strategies.BacktestRun(data, config, spec)
	case args[0] == "walk" && len(args) == 2:
		candidates := []strategies.Spec{{Name: "buy-hold"}, {Name: "equal-weight", Every: *every},
			{Name: "momentum", Lookback: *lookback, Top: *top, Every: *every},
			{Name: "value-quality", Top: *top, Every: *every}}
		return strategies.WalkForward(data, config, candidates, strategies.Window{Train: *train, Validation: *validation, Holdout: *holdout, Step: *step})
	default:
		return nil, errors.New("unexpected backtest arguments")
	}
}

func main() {
	value, err := run(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if err = json.NewEncoder(os.Stdout).Encode(value); err != nil {
		log.Fatal(err)
	}
}
