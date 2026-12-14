package marketdata

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

type Availability string

const (
	Public   Availability = "public"
	Observed Availability = "observed"
)

type Instrument struct {
	ID       string `json:"id"`
	Currency string `json:"currency"`
	Calendar string `json:"calendar"`
}

type Revision struct {
	RawHash          string            `json:"raw_hash,omitempty"`
	Ingested         time.Time         `json:"ingested,omitzero"`
	ID               string            `json:"id"`
	Instrument       Instrument        `json:"instrument"`
	Provider         string            `json:"provider"`
	ProviderID       string            `json:"provider_id"`
	ProviderRevision string            `json:"provider_revision"`
	Kind             string            `json:"kind"`
	Series           string            `json:"series"`
	Effective        string            `json:"effective"`
	Published        time.Time         `json:"published"`
	Known            time.Time         `json:"known"`
	SourceURL        string            `json:"source_url"`
	Value            map[string]string `json:"value"`
}

var (
	identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._/-]{0,127}$`)
	currency   = regexp.MustCompile(`^[A-Z]{3}$`)
	decimal    = regexp.MustCompile(`^-?[0-9]{1,32}(\.[0-9]{1,24})?([eE][+-]?[0-9]{1,3})?$`)
)

func number(text string) *big.Rat {
	if !decimal.MatchString(text) {
		return nil
	}
	result, _ := new(big.Rat).SetString(text)
	return result
}

func content(text string, limit int) bool {
	return text != "" && len(text) <= limit && strings.IndexFunc(text, unicode.IsControl) < 0
}

func (r Revision) Normalize() (Revision, error) {
	for _, item := range []string{r.Instrument.ID, r.Instrument.Calendar, r.Provider, r.Kind, r.Series} {
		if !identifier.MatchString(item) {
			return Revision{}, errors.New("invalid canonical identifier")
		}
	}
	date, err := time.Parse(time.DateOnly, r.Effective)
	if err != nil || date.Year() == 0 || !currency.MatchString(r.Instrument.Currency) ||
		!content(r.ProviderID, 256) || !content(r.ProviderRevision, 256) ||
		r.Published.IsZero() || r.Known.IsZero() || r.Known.Before(r.Published) ||
		r.Published.Nanosecond()%1000 != 0 || r.Known.Nanosecond()%1000 != 0 ||
		r.Published.Year() < 1 || r.Known.Year() > 9999 {
		return Revision{}, errors.New("invalid revision identity or timestamps")
	}
	if r.SourceURL != "" {
		link, err := url.Parse(r.SourceURL)
		if err != nil || !content(r.SourceURL, 2048) || link.Hostname() == "" || link.User != nil ||
			(link.Scheme != "https" && link.Scheme != "fixture") {
			return Revision{}, errors.New("invalid source URL")
		}
	}
	if !r.validValue() {
		return Revision{}, errors.New("invalid revision value or adjustment basis")
	}
	r.RawHash = ""
	r.Ingested = time.Time{}
	r.Published = r.Published.UTC()
	r.Known = r.Known.UTC()
	identity := r
	identity.ID = ""
	identity.Known = time.Time{}
	blob, err := json.Marshal(identity)
	if err != nil {
		return Revision{}, err
	}
	sum := sha256.Sum256(blob)
	r.ID = hex.EncodeToString(sum[:])
	return r, nil
}

func (r Revision) validValue() bool {
	value := r.Value["value"]
	switch r.Kind {
	case "bar":
		if r.Series != "raw" && r.Series != "split_adjusted" && r.Series != "total_return" {
			return false
		}
		closePrice := number(r.Value["close"])
		if closePrice == nil || closePrice.Sign() <= 0 {
			return false
		}
		open, high, low := number(r.Value["open"]), number(r.Value["high"]), number(r.Value["low"])
		if len(r.Value) == 1 {
			return true
		}
		volume := number(r.Value["volume"])
		return len(r.Value) == 5 && open != nil && high != nil && low != nil &&
			volume != nil && volume.Sign() >= 0 && volume.IsInt() && low.Sign() > 0 &&
			high.Cmp(open) >= 0 && high.Cmp(closePrice) >= 0 &&
			low.Cmp(open) <= 0 && low.Cmp(closePrice) <= 0
	case "ticker":
		return len(r.Value) == 1 && identifier.MatchString(value)
	case "session":
		return len(r.Value) == 1 && (value == "open" || value == "closed")
	case "action":
		n := number(value)
		return len(r.Value) == 1 && n != nil && n.Sign() > 0 && (r.Series == "split" || r.Series == "dividend")
	case "holding", "fact":
		return len(r.Value) == 1 && number(value) != nil
	case "news":
		return (len(r.Value) == 1 || (len(r.Value) == 2 && content(r.Value["excerpt"], 512))) &&
			content(r.Value["title"], 256)
	default:
		return false
	}
}

func (r Revision) AvailableAt(at time.Time, mode Availability) bool {
	if at.Before(r.Published) {
		return false
	}
	return mode == Public || (mode == Observed && !at.Before(r.Known))
}

// Select returns one eligible revision per provider series and effective date.
// The deterministic ID tie-breaker does not infer ordering when timestamps tie.
func Select(revisions []Revision, at time.Time, mode Availability) []Revision {
	type key struct{ instrument, provider, kind, series, effective string }
	latest := make(map[key]Revision)
	for _, r := range revisions {
		if !r.AvailableAt(at, mode) {
			continue
		}
		group := key{r.Instrument.ID, r.Provider, r.Kind, r.Series, r.Effective}
		previous, found := latest[group]
		if !found || r.Published.After(previous.Published) ||
			(r.Published.Equal(previous.Published) && r.ID > previous.ID) {
			latest[group] = r
		}
	}
	result := make([]Revision, 0, len(latest))
	for _, r := range latest {
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}
