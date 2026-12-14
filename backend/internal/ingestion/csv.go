package ingestion

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

var columns = []string{"instrument", "currency", "calendar", "provider", "provider_id", "revision", "kind", "series",
	"effective", "published", "known", "source_url", "open", "high", "low", "close", "volume", "value"}

const MaxRows = 1000

func CSV(reader io.Reader) ([]marketdata.Revision, error) {
	data, err := io.ReadAll(io.LimitReader(reader, storage.MaxArtifact+1))
	if err != nil {
		return nil, err
	}
	if len(data) > storage.MaxArtifact || !utf8.Valid(data) {
		return nil, errors.New("CSV is too large or is not UTF-8")
	}
	csvReader := csv.NewReader(strings.NewReader(string(data)))
	header, err := csvReader.Read()
	if err != nil || !slices.Equal(header, columns) {
		return nil, errors.New("unexpected CSV header")
	}
	var results []marketdata.Revision
	for row := 2; ; row++ {
		fields, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(results) == MaxRows {
			return nil, fmt.Errorf("invalid or oversized CSV at row %d", row)
		}
		published, err := time.Parse(time.RFC3339Nano, fields[9])
		if err != nil {
			return nil, fmt.Errorf("invalid publication timestamp at row %d", row)
		}
		known, err := time.Parse(time.RFC3339Nano, fields[10])
		if err != nil {
			return nil, fmt.Errorf("invalid observation timestamp at row %d", row)
		}
		value := make(map[string]string)
		for i, field := range columns[12:] {
			if fields[12+i] != "" {
				value[field] = fields[12+i]
			}
		}
		revision, err := (marketdata.Revision{
			Instrument: marketdata.Instrument{ID: fields[0], Currency: fields[1], Calendar: fields[2]},
			Provider:   fields[3], ProviderID: fields[4], ProviderRevision: fields[5], Kind: fields[6], Series: fields[7],
			Effective: fields[8], Published: published, Known: known, SourceURL: fields[11], Value: value,
		}).Normalize()
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", row, err)
		}
		results = append(results, revision)
	}
	if len(results) == 0 {
		return nil, errors.New("CSV has no records")
	}
	return results, nil
}
