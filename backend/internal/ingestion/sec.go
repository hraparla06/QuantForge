package ingestion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type filingColumns struct {
	Accession []string `json:"accessionNumber"`
	Accepted  []string `json:"acceptanceDateTime"`
}

type secSubmissions struct {
	Filings struct {
		Recent filingColumns `json:"recent"`
		Files  []struct {
			Name string `json:"name"`
		} `json:"files"`
	} `json:"filings"`
}

type SECRequest struct {
	CIK      string
	Taxonomy string
	Tag      string
	Unit     string
	Calendar string
	Currency string
}

type SECBundle struct {
	Submissions json.RawMessage   `json:"submissions"`
	Pages       []json.RawMessage `json:"pages,omitempty"`
	Facts       json.RawMessage   `json:"facts"`
}

var (
	accession   = regexp.MustCompile(`^[0-9]{10}-[0-9]{2}-[0-9]{6}$`)
	cikPattern  = regexp.MustCompile(`^[0-9]{1,10}$`)
	component   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	unitPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,23}$`)
)

func (request SECRequest) cik() (string, error) {
	if !cikPattern.MatchString(request.CIK) || !component.MatchString(request.Taxonomy) ||
		!component.MatchString(request.Tag) || !unitPattern.MatchString(request.Unit) {
		return "", errors.New("invalid SEC CIK, taxonomy, tag or unit")
	}
	value, err := strconv.ParseUint(request.CIK, 10, 64)
	if err != nil || value == 0 {
		return "", errors.New("invalid SEC CIK")
	}
	return fmt.Sprintf("%010d", value), nil
}

func FetchSEC(ctx context.Context, client *Client, request SECRequest, pages int) ([]byte, error) {
	cik, err := request.cik()
	if err != nil {
		return nil, err
	}
	if pages < 0 || pages > 4 {
		return nil, errors.New("SEC pagination limit must be 0–4")
	}
	const origin = "https://data.sec.gov"
	submission, err := client.Get(ctx, origin+"/submissions/CIK"+cik+".json")
	if err != nil {
		return nil, err
	}
	var decoded secSubmissions
	if err = json.Unmarshal(submission, &decoded); err != nil {
		return nil, err
	}
	bundle := SECBundle{Submissions: submission}
	facts, err := client.Get(ctx, origin+"/api/xbrl/companyfacts/CIK"+cik+".json")
	if err != nil {
		return nil, err
	}
	bundle.Facts = facts
	size := len(submission) + len(facts)
	pattern := regexp.MustCompile(`^CIK` + cik + `-submissions-[0-9]{3,6}\.json$`)
	for _, page := range decoded.Filings.Files[:min(pages, len(decoded.Filings.Files))] {
		if !pattern.MatchString(page.Name) {
			return nil, errors.New("unexpected SEC historical page name")
		}
		data, err := client.Get(ctx, origin+"/submissions/"+page.Name)
		if err != nil {
			return nil, err
		}
		size += len(data)
		if size > storage.MaxArtifact {
			return nil, errors.New("SEC archive exceeds artifact limit")
		}
		bundle.Pages = append(bundle.Pages, data)
	}
	return json.Marshal(bundle)
}

// SEC normalizes one requested series. Rows without an exact accession
// acceptance timestamp are skipped rather than backdated from filing dates.
func SEC(raw []byte, request SECRequest, observed time.Time) ([]marketdata.Revision, error) {
	cik, err := request.cik()
	if err != nil {
		return nil, err
	}
	var bundle SECBundle
	if err = json.Unmarshal(raw, &bundle); err != nil {
		return nil, err
	}
	if len(bundle.Pages) > 4 {
		return nil, errors.New("too many historical submission pages")
	}
	var submissions secSubmissions
	if err = json.Unmarshal(bundle.Submissions, &submissions); err != nil {
		return nil, err
	}
	index := make(map[string]time.Time)
	add := func(columns filingColumns) error {
		if len(columns.Accession) != len(columns.Accepted) {
			return errors.New("SEC filing columns are out of alignment")
		}
		for i, id := range columns.Accession {
			if !accession.MatchString(id) {
				return errors.New("malformed SEC accession")
			}
			accepted, err := time.Parse(time.RFC3339Nano, columns.Accepted[i])
			if err != nil {
				continue
			}
			if prior, found := index[id]; found && !prior.Equal(accepted) {
				return errors.New("conflicting acceptance instants")
			}
			index[id] = accepted
		}
		return nil
	}
	if err = add(submissions.Filings.Recent); err != nil {
		return nil, err
	}
	for _, page := range bundle.Pages {
		var records filingColumns
		if err = json.Unmarshal(page, &records); err != nil {
			return nil, err
		}
		if err = add(records); err != nil {
			return nil, err
		}
	}
	type fact struct {
		Accession string      `json:"accn"`
		Start     string      `json:"start"`
		End       string      `json:"end"`
		Value     json.Number `json:"val"`
	}
	var envelope struct {
		CIK   json.Number `json:"cik"`
		Facts map[string]map[string]struct {
			Units map[string][]fact `json:"units"`
		} `json:"facts"`
	}
	if err = json.Unmarshal(bundle.Facts, &envelope); err != nil {
		return nil, err
	}
	if envelope.CIK.String() != strings.TrimLeft(cik, "0") {
		return nil, errors.New("SEC facts CIK does not match request")
	}
	facts, exists := envelope.Facts[request.Taxonomy][request.Tag].Units[request.Unit]
	if !exists || len(facts) > MaxRows {
		return nil, errors.New("SEC series is absent or exceeds row limit")
	}
	var revisions []marketdata.Revision
	for _, item := range facts {
		published, ok := index[item.Accession]
		if !ok {
			continue
		}
		series := request.Taxonomy + ":" + request.Tag + ":" + request.Unit
		if item.Start != "" {
			if _, err := time.Parse(time.DateOnly, item.Start); err != nil || item.Start > item.End {
				return nil, errors.New("invalid SEC reporting period")
			}
			series += ":" + item.Start
		}
		revision, err := (marketdata.Revision{
			Instrument: marketdata.Instrument{ID: "sec:" + cik, Currency: request.Currency, Calendar: request.Calendar},
			Provider:   "sec", ProviderID: cik, ProviderRevision: item.Accession, Kind: "fact", Series: series,
			Effective: item.End, Published: published, Known: observed,
			SourceURL: "https://www.sec.gov/Archives/edgar/data/" + strings.TrimLeft(cik, "0") + "/" + strings.ReplaceAll(item.Accession, "-", "") + "/",
			Value:     map[string]string{"value": item.Value.String()},
		}).Normalize()
		if err != nil {
			return nil, err
		}
		revisions = append(revisions, revision)
	}
	if len(revisions) == 0 {
		return nil, errors.New("no SEC facts with exact acceptance instants")
	}
	return revisions, nil
}
