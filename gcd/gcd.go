// Package gcd is the library behind the gcd command line:
// the HTTP client, pacing, and the typed data models for the
// Grand Comics Database public JSON API at www.comics.org.
//
// The GCD API is open: no API key, no auth. The site is behind
// Cloudflare; requests from non-residential IPs may be challenged.
// This client paces requests and retries transient failures.
package gcd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Host is the GCD hostname.
const Host = "www.comics.org"

// BaseURL is the root every API request is built from.
const BaseURL = "https://" + Host

// DefaultUserAgent identifies the client to the GCD server.
const DefaultUserAgent = "gcd-cli/dev (+https://github.com/tamnd/gcd-cli)"

// ErrNotFound is returned when the GCD API returns an empty result for a resource.
var ErrNotFound = errors.New("not found")

// ErrCloudflare is returned when the GCD server returns a Cloudflare challenge page.
var ErrCloudflare = errors.New("comics.org returned a Cloudflare challenge; try again from a residential IP")

// Config holds constructor parameters for Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults for the GCD API.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      500 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client is a rate-limited HTTP client for the GCD JSON API.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// pace blocks until at least cfg.Rate has elapsed since the last request.
// Must be called before each outgoing request with mu held if needed;
// here it acquires mu itself so callers do not need to.
func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

// get fetches a URL with retries on transient errors.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			wait := time.Duration(attempt) * 500 * time.Millisecond
			if wait > 5*time.Second {
				wait = 5 * time.Second
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}

	// Detect Cloudflare challenge page.
	if isCloudflare(b) {
		return nil, false, ErrCloudflare
	}

	return b, false, nil
}

// isCloudflare detects a Cloudflare HTML challenge response.
func isCloudflare(body []byte) bool {
	s := string(body[:min(len(body), 512)])
	return strings.Contains(s, "cf-browser-verification") ||
		(strings.HasPrefix(s, "<!DOCTYPE") && strings.Contains(s, "Just a moment"))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// getJSON fetches a URL and JSON-decodes the response body into v.
func (c *Client) getJSON(ctx context.Context, rawURL string, v any) error {
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decode %s: %w", rawURL, err)
	}
	return nil
}

// ---- API types ----

// Country is a GCD country record.
type Country struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// Language is a GCD language record.
type Language struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// PublisherStub is the publisher embedded in search and series results.
type PublisherStub struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// searchResponse is the paginated list wrapper the GCD search API returns.
type searchResponse[T any] struct {
	Count    int    `json:"count"`
	Next     string `json:"next"`
	Previous string `json:"previous"`
	Results  []T    `json:"results"`
}

// rawSeries is the JSON shape of a series in a search or list result.
type rawSeries struct {
	ID         int           `json:"id"`
	Name       string        `json:"name"`
	YearBegan  int           `json:"year_began"`
	YearEnded  *int          `json:"year_ended"`
	IssueCount int           `json:"issue_count"`
	Publisher  PublisherStub `json:"publisher"`
	Country    Country       `json:"country"`
	Language   Language      `json:"language"`
	URL        string        `json:"url"`
}

// rawIssue is the JSON shape of an issue in a series issues list.
type rawIssue struct {
	ID              int    `json:"id"`
	Number          string `json:"number"`
	Title           string `json:"title"`
	PublicationDate string `json:"publication_date"`
	OnSaleDate      string `json:"on_sale_date"`
	Price           string `json:"price"`
	PageCount       *int   `json:"page_count"`
	CoverDate       string `json:"cover_date"`
	URL             string `json:"url"`
}

// rawPublisher is the JSON shape of a publisher detail.
type rawPublisher struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Country     Country `json:"country"`
	YearBegan   *int    `json:"year_began"`
	YearEnded   *int    `json:"year_ended"`
	SeriesCount int     `json:"series_count"`
	URL         string  `json:"url"`
}

// ---- Flat row types for rendering ----

// SeriesRow is a flat record suitable for all output formats.
type SeriesRow struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	YearBegan  int    `json:"year_began"`
	YearEnded  string `json:"year_ended"`
	IssueCount int    `json:"issue_count"`
	Publisher  string `json:"publisher"`
	Country    string `json:"country"`
	Language   string `json:"language"`
	URL        string `json:"url"`
}

// IssueRow is a flat issue record.
type IssueRow struct {
	ID              int    `json:"id"`
	Number          string `json:"number"`
	Title           string `json:"title"`
	PublicationDate string `json:"publication_date"`
	OnSaleDate      string `json:"on_sale_date"`
	Price           string `json:"price"`
	PageCount       string `json:"page_count"`
	CoverDate       string `json:"cover_date"`
	URL             string `json:"url"`
}

// PublisherRow is a flat publisher record.
type PublisherRow struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Country     string `json:"country"`
	YearBegan   string `json:"year_began"`
	YearEnded   string `json:"year_ended"`
	SeriesCount int    `json:"series_count"`
	URL         string `json:"url"`
}

// toSeriesRow converts a rawSeries into a SeriesRow.
func toSeriesRow(r rawSeries) SeriesRow {
	ye := ""
	if r.YearEnded != nil {
		ye = strconv.Itoa(*r.YearEnded)
	}
	return SeriesRow{
		ID:         r.ID,
		Name:       r.Name,
		YearBegan:  r.YearBegan,
		YearEnded:  ye,
		IssueCount: r.IssueCount,
		Publisher:  r.Publisher.Name,
		Country:    r.Country.Name,
		Language:   r.Language.Name,
		URL:        r.URL,
	}
}

// toIssueRow converts a rawIssue into an IssueRow.
func toIssueRow(r rawIssue) IssueRow {
	pc := ""
	if r.PageCount != nil {
		pc = strconv.Itoa(*r.PageCount)
	}
	return IssueRow{
		ID:              r.ID,
		Number:          r.Number,
		Title:           r.Title,
		PublicationDate: r.PublicationDate,
		OnSaleDate:      r.OnSaleDate,
		Price:           r.Price,
		PageCount:       pc,
		CoverDate:       r.CoverDate,
		URL:             r.URL,
	}
}

// toPublisherRow converts a rawPublisher into a PublisherRow.
func toPublisherRow(r rawPublisher) PublisherRow {
	yb := ""
	if r.YearBegan != nil {
		yb = strconv.Itoa(*r.YearBegan)
	}
	ye := ""
	if r.YearEnded != nil {
		ye = strconv.Itoa(*r.YearEnded)
	}
	return PublisherRow{
		ID:          r.ID,
		Name:        r.Name,
		Country:     r.Country.Name,
		YearBegan:   yb,
		YearEnded:   ye,
		SeriesCount: r.SeriesCount,
		URL:         r.URL,
	}
}

// ---- API methods ----

// SearchSeries searches GCD for series matching q.
// limit is max results (1-100). offset is the start index for pagination.
func (c *Client) SearchSeries(ctx context.Context, q string, limit, offset int) ([]SeriesRow, error) {
	rawURL := c.searchURL("series", q, limit, offset)
	var resp searchResponse[rawSeries]
	if err := c.getJSON(ctx, rawURL, &resp); err != nil {
		return nil, err
	}
	out := make([]SeriesRow, len(resp.Results))
	for i, r := range resp.Results {
		out[i] = toSeriesRow(r)
	}
	return out, nil
}

// GetSeries fetches the full detail for a series by its numeric GCD ID.
func (c *Client) GetSeries(ctx context.Context, id int) (*SeriesRow, error) {
	rawURL := fmt.Sprintf("%s/series/%d/?format=json", c.cfg.BaseURL, id)
	var r rawSeries
	if err := c.getJSON(ctx, rawURL, &r); err != nil {
		return nil, err
	}
	row := toSeriesRow(r)
	return &row, nil
}

// GetIssues fetches one page of issues for a series.
// page is 1-indexed. Returns the issues and the total count.
func (c *Client) GetIssues(ctx context.Context, seriesID, page int) ([]IssueRow, int, error) {
	if page < 1 {
		page = 1
	}
	rawURL := fmt.Sprintf("%s/series/%d/issues/?format=json&page=%d",
		c.cfg.BaseURL, seriesID, page)
	var resp searchResponse[rawIssue]
	if err := c.getJSON(ctx, rawURL, &resp); err != nil {
		return nil, 0, err
	}
	out := make([]IssueRow, len(resp.Results))
	for i, r := range resp.Results {
		out[i] = toIssueRow(r)
	}
	return out, resp.Count, nil
}

// GetPublisher fetches details for a publisher by its numeric GCD ID.
func (c *Client) GetPublisher(ctx context.Context, id int) (*PublisherRow, error) {
	rawURL := fmt.Sprintf("%s/publisher/%d/?format=json", c.cfg.BaseURL, id)
	var r rawPublisher
	if err := c.getJSON(ctx, rawURL, &r); err != nil {
		return nil, err
	}
	row := toPublisherRow(r)
	return &row, nil
}

// searchURL builds the GCD search URL.
func (c *Client) searchURL(typ, q string, limit, offset int) string {
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	return fmt.Sprintf("%s/search/json/?q=%s&type=%s&limit=%d&start=%d",
		c.cfg.BaseURL,
		url.QueryEscape(q),
		url.QueryEscape(typ),
		limit,
		offset,
	)
}
