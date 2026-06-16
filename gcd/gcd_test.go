package gcd_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tamnd/gcd-cli/gcd"
)

func TestDefaultConfig(t *testing.T) {
	cfg := gcd.DefaultConfig()
	if cfg.BaseURL == "" {
		t.Error("BaseURL is empty")
	}
	if cfg.UserAgent == "" {
		t.Error("UserAgent is empty")
	}
	if cfg.Rate <= 0 {
		t.Errorf("Rate = %v, want > 0", cfg.Rate)
	}
	if cfg.Retries <= 0 {
		t.Errorf("Retries = %d, want > 0", cfg.Retries)
	}
	if cfg.Timeout <= 0 {
		t.Errorf("Timeout = %v, want > 0", cfg.Timeout)
	}
}

func TestNewClientNotNil(t *testing.T) {
	c := gcd.NewClient(gcd.DefaultConfig())
	if c == nil {
		t.Fatal("NewClient returned nil")
	}
}

func TestSearchSeriesOK(t *testing.T) {
	resp := map[string]any{
		"count": 1,
		"results": []map[string]any{
			{
				"id":          34,
				"name":        "Batman",
				"year_began":  1940,
				"year_ended":  nil,
				"issue_count": 713,
				"publisher": map[string]any{
					"id":   78,
					"name": "DC Comics",
				},
				"country":  map[string]any{"id": 225, "code": "us", "name": "United States"},
				"language": map[string]any{"id": 25, "code": "en", "name": "English"},
				"url":      "https://www.comics.org/series/34/",
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request has no User-Agent")
		}
		if r.Header.Get("Accept") == "" {
			t.Error("request has no Accept header")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	cfg := gcd.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := gcd.NewClient(cfg)

	rows, err := c.SearchSeries(context.Background(), "batman", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("len(rows) = %d, want 1", len(rows))
	}
	if rows[0].ID != 34 {
		t.Errorf("ID = %d, want 34", rows[0].ID)
	}
	if rows[0].Name != "Batman" {
		t.Errorf("Name = %q, want Batman", rows[0].Name)
	}
	if rows[0].Publisher != "DC Comics" {
		t.Errorf("Publisher = %q, want DC Comics", rows[0].Publisher)
	}
	if rows[0].IssueCount != 713 {
		t.Errorf("IssueCount = %d, want 713", rows[0].IssueCount)
	}
}

func TestGetSeriesOK(t *testing.T) {
	raw := map[string]any{
		"id":          34,
		"name":        "Batman",
		"year_began":  1940,
		"year_ended":  nil,
		"issue_count": 713,
		"publisher":   map[string]any{"id": 78, "name": "DC Comics"},
		"country":     map[string]any{"id": 225, "code": "us", "name": "United States"},
		"language":    map[string]any{"id": 25, "code": "en", "name": "English"},
		"url":         "https://www.comics.org/series/34/",
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(raw)
	}))
	defer srv.Close()

	cfg := gcd.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := gcd.NewClient(cfg)

	row, err := c.GetSeries(context.Background(), 34)
	if err != nil {
		t.Fatal(err)
	}
	if row.ID != 34 {
		t.Errorf("ID = %d, want 34", row.ID)
	}
	if row.Name != "Batman" {
		t.Errorf("Name = %q, want Batman", row.Name)
	}
}

func TestGetIssuesOK(t *testing.T) {
	resp := map[string]any{
		"count": 2,
		"results": []map[string]any{
			{
				"id":               11111,
				"number":           "1",
				"title":            "The Batman",
				"publication_date": "Spring 1940",
				"on_sale_date":     "1940-03-30",
				"price":            "0.10",
				"page_count":       68,
				"cover_date":       "1940-03",
				"url":              "https://www.comics.org/issue/11111/",
			},
			{
				"id":               11112,
				"number":           "2",
				"title":            "The Crime Syndicate",
				"publication_date": "Summer 1940",
				"on_sale_date":     nil,
				"price":            "0.10",
				"page_count":       nil,
				"cover_date":       "1940-06",
				"url":              "https://www.comics.org/issue/11112/",
			},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	cfg := gcd.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := gcd.NewClient(cfg)

	rows, count, err := c.GetIssues(context.Background(), 34, 1)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf("count = %d, want 2", count)
	}
	if len(rows) != 2 {
		t.Fatalf("len(rows) = %d, want 2", len(rows))
	}
	if rows[0].Number != "1" {
		t.Errorf("Number = %q, want 1", rows[0].Number)
	}
	if rows[0].PageCount != "68" {
		t.Errorf("PageCount = %q, want 68", rows[0].PageCount)
	}
	if rows[1].PageCount != "" {
		t.Errorf("PageCount = %q, want empty for nil", rows[1].PageCount)
	}
}

func TestGetPublisherOK(t *testing.T) {
	yr := 1934
	raw := map[string]any{
		"id":           78,
		"name":         "DC Comics",
		"country":      map[string]any{"id": 225, "code": "us", "name": "United States"},
		"year_began":   yr,
		"year_ended":   nil,
		"series_count": 1234,
		"url":          "https://www.comics.org/publisher/78/",
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(raw)
	}))
	defer srv.Close()

	cfg := gcd.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := gcd.NewClient(cfg)

	row, err := c.GetPublisher(context.Background(), 78)
	if err != nil {
		t.Fatal(err)
	}
	if row.ID != 78 {
		t.Errorf("ID = %d, want 78", row.ID)
	}
	if row.Name != "DC Comics" {
		t.Errorf("Name = %q, want DC Comics", row.Name)
	}
	if row.Country != "United States" {
		t.Errorf("Country = %q, want United States", row.Country)
	}
	if row.YearBegan != "1934" {
		t.Errorf("YearBegan = %q, want 1934", row.YearBegan)
	}
	if row.YearEnded != "" {
		t.Errorf("YearEnded = %q, want empty for nil", row.YearEnded)
	}
}

func TestGetNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	cfg := gcd.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 0
	c := gcd.NewClient(cfg)

	_, err := c.GetSeries(context.Background(), 99999)
	if err == nil {
		t.Fatal("expected error for 404, got nil")
	}
}

func TestGet503Retry(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			http.Error(w, "server error", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{"count": 0, "results": []any{}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	cfg := gcd.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 2
	c := gcd.NewClient(cfg)

	_, err := c.SearchSeries(context.Background(), "test", 5, 0)
	if err != nil {
		t.Fatalf("unexpected error after retry: %v", err)
	}
	if calls < 2 {
		t.Errorf("expected at least 2 calls, got %d", calls)
	}
}

func TestContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	cfg := gcd.DefaultConfig()
	cfg.Rate = 0
	cfg.Retries = 0
	c := gcd.NewClient(cfg)

	_, err := c.SearchSeries(ctx, "batman", 5, 0)
	if err == nil {
		t.Error("expected error with cancelled context, got nil")
	}
}

func TestPaceSequential(t *testing.T) {
	var times []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		times = append(times, time.Now())
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{"count": 0, "results": []any{}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	cfg := gcd.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 50 * time.Millisecond
	cfg.Retries = 0
	c := gcd.NewClient(cfg)

	ctx := context.Background()
	_, _ = c.SearchSeries(ctx, "a", 1, 0)
	_, _ = c.SearchSeries(ctx, "b", 1, 0)

	if len(times) < 2 {
		t.Fatalf("expected at least 2 requests, got %d", len(times))
	}
	gap := times[1].Sub(times[0])
	if gap < 40*time.Millisecond {
		t.Errorf("requests too close: gap = %v, want >= 40ms", gap)
	}
}

func TestSeriesRowRoundTrip(t *testing.T) {
	want := gcd.SeriesRow{
		ID:         34,
		Name:       "Batman",
		YearBegan:  1940,
		YearEnded:  "",
		IssueCount: 713,
		Publisher:  "DC Comics",
		Country:    "United States",
		Language:   "English",
		URL:        "https://www.comics.org/series/34/",
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got gcd.SeriesRow
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.ID != want.ID || got.Name != want.Name || got.Publisher != want.Publisher {
		t.Errorf("round-trip mismatch: got %+v, want %+v", got, want)
	}
}

func TestIssueRowRoundTrip(t *testing.T) {
	want := gcd.IssueRow{
		ID:              11111,
		Number:          "1",
		Title:           "The Batman",
		PublicationDate: "Spring 1940",
		OnSaleDate:      "1940-03-30",
		Price:           "0.10",
		PageCount:       "68",
		CoverDate:       "1940-03",
		URL:             "https://www.comics.org/issue/11111/",
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got gcd.IssueRow
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Number != want.Number || got.Price != want.Price {
		t.Errorf("round-trip mismatch: got %+v, want %+v", got, want)
	}
}

func TestPublisherRowRoundTrip(t *testing.T) {
	want := gcd.PublisherRow{
		ID:          78,
		Name:        "DC Comics",
		Country:     "United States",
		YearBegan:   "1934",
		YearEnded:   "",
		SeriesCount: 1234,
		URL:         "https://www.comics.org/publisher/78/",
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got gcd.PublisherRow
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != want.Name || got.SeriesCount != want.SeriesCount {
		t.Errorf("round-trip mismatch: got %+v, want %+v", got, want)
	}
}

func TestErrNotFound(t *testing.T) {
	if gcd.ErrNotFound == nil {
		t.Error("ErrNotFound is nil")
	}
	if gcd.ErrNotFound.Error() == "" {
		t.Error("ErrNotFound has empty message")
	}
}

func TestHostConstant(t *testing.T) {
	if gcd.Host != "www.comics.org" {
		t.Errorf("Host = %q, want www.comics.org", gcd.Host)
	}
}

func TestSearchSeriesURLParameters(t *testing.T) {
	var gotURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.String()
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{"count": 0, "results": []any{}}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	cfg := gcd.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 0
	c := gcd.NewClient(cfg)

	_, _ = c.SearchSeries(context.Background(), "batman", 15, 30)
	if gotURL == "" {
		t.Fatal("server not called")
	}
	if !strings.Contains(gotURL, "limit=15") {
		t.Errorf("URL %q missing limit=15", gotURL)
	}
	if !strings.Contains(gotURL, "start=30") {
		t.Errorf("URL %q missing start=30", gotURL)
	}
	if !strings.Contains(gotURL, "type=series") {
		t.Errorf("URL %q missing type=series", gotURL)
	}
}
