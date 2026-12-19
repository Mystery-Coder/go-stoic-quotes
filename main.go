package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const StoicQuotesURL = "https://stoic.tekloon.net/stoic-quote" //Stoic Quotes
const DuneQuotesURL = "https://api.duniverse.space/v1/random"
const JSONFileName = "quoteOfTheDay.json"
const dateLayout = "2006-01-02"

var upstreamClient = &http.Client{Timeout: 5 * time.Second}

type StoicQuoteResponse struct {
	Data QuoteData `json:"data"`
}

type DuneQuoteAuthor struct {
	Name string `json:"name"`
}

type DuneQuoteData struct {
	Title  string          `json:"title"`
	Author DuneQuoteAuthor `json:"author"`
}

type DuneQuoteResponse struct {
	Text string        `json:"text"`
	Book DuneQuoteData `json:"book"`
}

type QuoteData struct {
	Quote  string `json:"quote"`
	Author string `json:"author"`
}

type QuoteDataFile struct {
	Data  QuoteData `json:"data"`
	Date  string    `json:"date"`
	Theme string    `json:"theme"`
}

type dailyQuoteStore struct {
	mu    sync.Mutex
	path  string
	fetch func() (QuoteData, error)
}

func (quote QuoteData) valid() bool {
	return strings.TrimSpace(quote.Quote) != "" && strings.TrimSpace(quote.Author) != ""
}

func fetchQuote() (QuoteData, error) {
	if rand.IntN(2) == 0 {
		var response StoicQuoteResponse
		err := fetchQuoteResponse(StoicQuotesURL, &response)
		return response.Data, err
	}

	var response DuneQuoteResponse
	if err := fetchQuoteResponse(DuneQuotesURL, &response); err != nil {
		return QuoteData{}, err
	}
	author := response.Book.Author.Name
	if strings.TrimSpace(author) != "" && strings.TrimSpace(response.Book.Title) != "" {
		author += "(" + response.Book.Title + ")"
	}
	return QuoteData{Quote: response.Text, Author: author}, nil
}

func fetchQuoteResponse(url string, response any) error {
	res, err := upstreamClient.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("quote source %s returned %s", url, res.Status)
	}
	const maxResponseSize = 1 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseSize+1))
	if err != nil {
		return err
	}
	if len(body) > maxResponseSize {
		return fmt.Errorf("quote source %s returned an oversized response", url)
	}
	return json.Unmarshal(body, response)
}

func readQuoteFile(path string) (QuoteDataFile, error) {
	var record QuoteDataFile
	body, err := os.ReadFile(path)
	if err != nil {
		return record, err
	}
	if err := json.Unmarshal(body, &record); err != nil {
		return QuoteDataFile{}, err
	}
	if _, err := time.Parse(dateLayout, record.Date); err != nil || !record.Data.valid() {
		return QuoteDataFile{}, fmt.Errorf("invalid daily quote record")
	}
	return record, nil
}

func writeQuoteFile(path string, record QuoteDataFile) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".daily-quote-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(record); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (store *dailyQuoteStore) dailyQuote() (QuoteDataFile, error) {
	store.mu.Lock()
	defer store.mu.Unlock()

	record, err := readQuoteFile(store.path)
	if err != nil && !os.IsNotExist(err) {
		log.Printf("Read daily quote: %v", err)
	}

	_, hasTheme := Themes[record.Theme]
	needsTheme := record.Date != "" && !hasTheme
	if needsTheme {
		// Older quote files have no theme. Give them a stable palette even if storage is read-only.
		record.Theme = "default"
	}

	if record.Date != time.Now().UTC().Format(dateLayout) {
		quote, err := store.fetch()
		if err == nil && !quote.valid() {
			err = fmt.Errorf("upstream response is missing a quote or author")
		}
		if err == nil {
			next := QuoteDataFile{
				Data:  quote,
				Date:  time.Now().UTC().Format(dateLayout),
				Theme: getRandomTheme(record.Theme),
			}
			err = writeQuoteFile(store.path, next)
			if err == nil {
				return next, nil
			}
		}
		log.Printf("Refresh daily quote: %v", err)
		if record.Date == "" {
			return QuoteDataFile{}, err
		}
	}

	if needsTheme {
		if err := writeQuoteFile(store.path, record); err != nil {
			log.Printf("Save daily quote theme: %v", err)
		}
	}
	return record, nil
}

func newRouter(store *dailyQuoteStore) *gin.Engine {
	r := gin.Default()

	r.GET("/", func(c *gin.Context) {
		c.File("./demo/index.html")
	})
	r.Static("/static", "./demo")

	r.GET("/stoic-quote", func(c *gin.Context) {
		c.Header("Cache-Control", "no-cache")
		record, err := store.dailyQuote()
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "daily quote unavailable"})
			return
		}
		c.JSON(http.StatusOK, struct {
			QuoteData
			Date  string     `json:"date"`
			Theme namedTheme `json:"theme"`
		}{
			QuoteData: record.Data,
			Date:      record.Date,
			Theme:     dailyTheme(record.Theme),
		})
	})

	r.GET("/stoic-quote-svg", func(c *gin.Context) {
		record, err := store.dailyQuote()
		if err != nil {
			c.Header("Cache-Control", "no-cache")
			c.String(http.StatusServiceUnavailable, "daily quote unavailable")
			return
		}
		themeName := c.DefaultQuery("theme", "default")
		cacheControl := "public, max-age=86400"
		if themeName == "daily" || record.Date != time.Now().UTC().Format(dateLayout) {
			cacheControl = "no-cache"
		}
		if themeName == "daily" {
			themeName = record.Theme
		}
		c.Header("Cache-Control", cacheControl)
		svg := renderQuoteSVG(record.Data.Author, record.Data.Quote, themeName)
		c.Data(http.StatusOK, "image/svg+xml", []byte(svg))
	})
	return r
}

func main() {
	path := os.Getenv("QUOTE_FILE_PATH")
	if path == "" {
		path = JSONFileName
	}
	r := newRouter(&dailyQuoteStore{path: path, fetch: fetchQuote})
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080" // fallback for local dev
	}
	r.Run(":" + port)
}
