package ingestion

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/marketdata"
)

func plain(text string, limit int) string {
	clean := strings.Join(strings.Fields(text), " ")
	if strings.ContainsAny(clean, "<>") || len(clean) > limit {
		return ""
	}
	return clean
}

// RSS accepts permissioned RSS 2.0 documents and retains only plain metadata.
// Publication times without an explicit timezone are not indexed.
func RSS(raw []byte, instrument marketdata.Instrument, host string, observed time.Time, allowExcerpt bool) ([]marketdata.Revision, error) {
	var feed struct {
		XMLName xml.Name `xml:"rss"`
		Items   []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			GUID        string `xml:"guid"`
			Published   string `xml:"pubDate"`
			Description string `xml:"description"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(raw, &feed); err != nil {
		return nil, err
	}
	if len(feed.Items) > MaxRows {
		return nil, errors.New("RSS exceeds item limit")
	}
	var records []marketdata.Revision
	for _, item := range feed.Items {
		link, err := url.Parse(strings.TrimSpace(item.Link))
		if err != nil || link.Scheme != "https" || !strings.EqualFold(host, link.Hostname()) ||
			link.User != nil || (link.Port() != "" && link.Port() != "443") {
			continue
		}
		link.Fragment = ""
		published, err := time.Parse(time.RFC1123Z, strings.TrimSpace(item.Published))
		if err != nil && strings.HasSuffix(item.Published, " GMT") {
			published, err = time.Parse(time.RFC1123, item.Published)
		}
		title := plain(item.Title, 256)
		if err != nil || title == "" || observed.Before(published) {
			continue
		}
		value := map[string]string{"title": title}
		if allowExcerpt {
			if excerpt := plain(item.Description, 512); excerpt != "" {
				value["excerpt"] = excerpt
			}
		}
		identity := strings.TrimSpace(item.GUID)
		if identity == "" {
			identity = link.String()
		}
		key := sha256.Sum256([]byte(identity))
		row, err := (marketdata.Revision{Instrument: instrument, Provider: "rss",
			ProviderID: hex.EncodeToString(key[:]), ProviderRevision: published.UTC().Format(time.RFC3339Nano),
			Kind: "news", Series: "item:" + hex.EncodeToString(key[:]), Effective: published.UTC().Format(time.DateOnly),
			Published: published, Known: observed, SourceURL: link.String(), Value: value}).Normalize()
		if err != nil {
			return nil, err
		}
		records = append(records, row)
	}
	if len(records) == 0 {
		return nil, errors.New("RSS has no eligible items")
	}
	return records, nil
}

// RSSArchive retains normalized metadata and a digest of the original feed.
// Parse failures can be quarantined by digest without retaining publisher text.
func RSSArchive(raw []byte, rows []marketdata.Revision) ([]byte, error) {
	digest := sha256.Sum256(raw)
	return json.Marshal(struct {
		OriginalSHA256 string                `json:"original_sha256"`
		Records        []marketdata.Revision `json:"records,omitempty"`
	}{hex.EncodeToString(digest[:]), rows})
}
