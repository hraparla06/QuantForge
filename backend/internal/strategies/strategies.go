package strategies

import (
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/hraparla06/QuantForge/backend/internal/replay"
)

type Spec struct {
	Name     string `json:"name"`
	Lookback int    `json:"lookback,omitempty"`
	Top      int    `json:"top,omitempty"`
	Every    int    `json:"every,omitempty"`
}

func equalWeights(assets []string) replay.Targets {
	result := make(replay.Targets, len(assets))
	if len(assets) == 0 {
		return result
	}
	weight, remainder := int64(10000/len(assets)), 10000%len(assets)
	for i, asset := range assets {
		result[asset] = weight
		if i < remainder {
			result[asset]++
		}
	}
	return result
}

type score struct {
	asset          string
	value, quality float64
}

func New(spec Spec) (replay.Strategy, error) {
	if spec.Every < 0 || spec.Lookback < 0 || spec.Top < 0 {
		return nil, errors.New("invalid strategy parameters")
	}
	if spec.Name != "buy-hold" && spec.Name != "equal-weight" && spec.Name != "momentum" && spec.Name != "value-quality" {
		return nil, errors.New("unknown deterministic strategy")
	}
	if spec.Name == "momentum" && (spec.Lookback < 1 || spec.Top < 1) ||
		spec.Name == "value-quality" && spec.Top < 1 {
		return nil, errors.New("missing factor selection parameters")
	}
	every := max(1, spec.Every)
	invested := false
	decisions := 0
	return func(view replay.View) (replay.Targets, error) {
		step := decisions
		decisions++
		if step%every != 0 || (invested && spec.Name == "buy-hold") {
			return nil, nil
		}
		var scores []score
		for _, asset := range view.Assets {
			history := view.History[asset]
			if len(history) == 0 || history[len(history)-1].Session != view.Session {
				continue
			}
			last := float64(history[len(history)-1].Price)
			switch spec.Name {
			case "momentum":
				if len(history) <= spec.Lookback {
					continue
				}
				scores = append(scores, score{asset: asset, value: last/float64(history[len(history)-1-spec.Lookback].Price) - 1})
			case "value-quality":
				facts, periods := view.Facts[asset], view.FactPeriods[asset]
				book, bookOK := facts["book_value_per_share_cents"]
				earnings, earningsOK := facts["net_income"]
				assets, assetsOK := facts["assets"]
				if !bookOK || !earningsOK || !assetsOK || assets <= 0 || periods["net_income"] != periods["assets"] {
					continue
				}
				value, quality := book/last, earnings/assets
				if math.IsInf(value, 0) || math.IsInf(quality, 0) {
					continue
				}
				scores = append(scores, score{asset: asset, value: value, quality: quality})
			default:
				scores = append(scores, score{asset: asset})
			}
		}
		if len(scores) == 0 {
			return nil, nil
		}
		slices.SortFunc(scores, rankValue)
		if spec.Name == "value-quality" {
			valueRank := make(map[string]int, len(scores))
			for i, s := range scores {
				valueRank[s.asset] = i
			}
			slices.SortFunc(scores, func(a, b score) int { return descending(a.quality, b.quality, a.asset, b.asset) })
			ranks := make(map[string]int, len(scores))
			for i, s := range scores {
				ranks[s.asset] = i + valueRank[s.asset]
			}
			slices.SortFunc(scores, func(a, b score) int {
				if ranks[a.asset] != ranks[b.asset] {
					return ranks[a.asset] - ranks[b.asset]
				}
				return strings.Compare(a.asset, b.asset)
			})
		}
		n := len(scores)
		if spec.Top > 0 {
			n = min(n, spec.Top)
		}
		selected := make([]string, n)
		for i, s := range scores[:n] {
			selected[i] = s.asset
		}
		invested = true
		return equalWeights(selected), nil
	}, nil
}

func rankValue(a, b score) int { return descending(a.value, b.value, a.asset, b.asset) }
func descending(a, b float64, first, second string) int {
	if a > b {
		return -1
	}
	if a < b {
		return 1
	}
	return strings.Compare(first, second)
}
