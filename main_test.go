package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func requestQuote(router http.Handler, path string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	return response
}

func TestDailyQuoteSharedAcrossEndpoints(t *testing.T) {
	path := filepath.Join(t.TempDir(), JSONFileName)
	previous := QuoteDataFile{
		Data:  QuoteData{Quote: "Yesterday's quote", Author: "Yesterday's author"},
		Date:  time.Now().UTC().AddDate(0, 0, -1).Format(dateLayout),
		Theme: "algolia",
	}
	if err := writeQuoteFile(path, previous); err != nil {
		t.Fatal(err)
	}

	quote := QuoteData{Quote: "“Think & act.”", Author: "A writer"}
	var fetches atomic.Int32
	fetch := func() (QuoteData, error) {
		fetches.Add(1)
		return quote, nil
	}
	router := newRouter(&dailyQuoteStore{path: path, fetch: fetch})
	const jsonPath = "/stoic-quote?theme=daily"
	const svgPath = "/stoic-quote-svg?theme=daily"
	paths := []string{jsonPath, svgPath, jsonPath, svgPath}
	responses := make([]*httptest.ResponseRecorder, len(paths))
	var pending sync.WaitGroup
	pending.Add(len(paths))
	for i, endpoint := range paths {
		go func() {
			defer pending.Done()
			responses[i] = requestQuote(router, endpoint)
		}()
	}
	pending.Wait()

	record, err := readQuoteFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if record.Date != time.Now().UTC().Format(dateLayout) || record.Data != quote || record.Theme == previous.Theme {
		t.Fatalf("unexpected new daily record: %+v", record)
	}
	for i, response := range responses {
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: status %d, headers %v", paths[i], response.Code, response.Header())
		}
		if paths[i] == svgPath {
			if body := response.Body.String(); !strings.Contains(body, makeThemeStyle(record.Theme)) ||
				!strings.Contains(body, "“Think &amp; act.”") || !strings.Contains(body, quote.Author) {
				t.Fatalf("daily SVG doesn't match the saved record: %s", body)
			}
			continue
		}
		var card struct {
			QuoteData
			Date  string     `json:"date"`
			Theme namedTheme `json:"theme"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &card); err != nil {
			t.Fatal(err)
		}
		if card.QuoteData != quote || card.Date != record.Date || card.Theme != dailyTheme(record.Theme) {
			t.Fatalf("daily JSON doesn't match the saved record: %+v", card)
		}
	}

	restarted := newRouter(&dailyQuoteStore{path: path, fetch: fetch})
	if response := requestQuote(restarted, jsonPath); response.Body.String() != responses[0].Body.String() {
		t.Fatalf("daily JSON changed after restart: %s", response.Body)
	}
	response := requestQuote(restarted, "/stoic-quote-svg?theme=algolia")
	if !strings.Contains(response.Body.String(), makeThemeStyle("algolia")) ||
		response.Header().Get("Cache-Control") != "public, max-age=86400" {
		t.Fatal("named SVG theme or its cache policy changed")
	}
	if got := fetches.Load(); got != 1 {
		t.Fatalf("upstream was called %d times; want 1", got)
	}
}

func TestDailyQuoteInvalidRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), JSONFileName)
	router := newRouter(&dailyQuoteStore{
		path: path,
		fetch: func() (QuoteData, error) {
			return QuoteData{Quote: "No valid attribution", Author: " "}, nil
		},
	})
	const jsonPath = "/stoic-quote?theme=daily"
	const svgPath = "/stoic-quote-svg?theme=daily"
	for _, endpoint := range []string{jsonPath, svgPath} {
		response := requestQuote(router, endpoint)
		if response.Code != http.StatusServiceUnavailable || response.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: status %d, headers %v", endpoint, response.Code, response.Header())
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("invalid refresh should not create a record, stat error: %v", err)
	}

	const legacy = `{"data":{"Quote":"A saved quote","Author":"A saved author"},"date":"2000-01-01"}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	response := requestQuote(router, jsonPath)
	const want = `{"quote":"A saved quote","author":"A saved author","date":"2000-01-01","theme":{"name":"default","quote":"#333333","author":"#2F80ED","background":"#FFFEFE","symbol":"#4C71F2"}}`
	if response.Code != http.StatusOK || response.Body.String() != want {
		t.Fatalf("wanted the original quote and date, got %d: %s", response.Code, response.Body)
	}
	response = requestQuote(router, svgPath)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), makeThemeStyle("default")) ||
		!strings.Contains(response.Body.String(), "A saved quote") {
		t.Fatalf("wanted the original SVG with the same palette, got %d: %s", response.Code, response.Body)
	}
}
