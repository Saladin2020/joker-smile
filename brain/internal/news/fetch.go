package news

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Faireconomy FF calendar (this week) — public JSON feed.
const DefaultFeedURL = "https://nfs.faireconomy.media/ff_calendar_thisweek.json"

type ffItem struct {
	Title    string `json:"title"`
	Country  string `json:"country"`
	Date     string `json:"date"`
	Impact   string `json:"impact"`
	Forecast string `json:"forecast"`
	Previous string `json:"previous"`
	Actual   string `json:"actual"`
}

// FetchAndSave downloads calendar, writes news_calendar.json, and loads in-memory.
func FetchAndSave(feedURL, outPath string) (Calendar, error) {
	if feedURL == "" {
		feedURL = DefaultFeedURL
	}
	client := &http.Client{Timeout: 25 * time.Second}
	req, err := http.NewRequest(http.MethodGet, feedURL, nil)
	if err != nil {
		return Calendar{}, err
	}
	req.Header.Set("User-Agent", "JokerSmileBrain/1.0")
	res, err := client.Do(req)
	if err != nil {
		return Calendar{}, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return Calendar{}, fmt.Errorf("news feed status %d: %s", res.StatusCode, string(b))
	}
	var items []ffItem
	if err := json.NewDecoder(res.Body).Decode(&items); err != nil {
		return Calendar{}, err
	}
	cal := Calendar{Events: make([]Event, 0, len(items))}
	for _, it := range items {
		impact := strings.ToLower(strings.TrimSpace(it.Impact))
		switch impact {
		case "high", "medium", "low":
		case "holiday":
			impact = "low"
		default:
			impact = "low"
		}
		cal.Events = append(cal.Events, Event{
			Time:     normalizeFFTime(it.Date),
			Currency: strings.ToUpper(it.Country),
			Title:    it.Title,
			Impact:   impact,
			Forecast: strings.TrimSpace(it.Forecast),
			Previous: strings.TrimSpace(it.Previous),
			Actual:   strings.TrimSpace(it.Actual),
		})
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return cal, err
	}
	b, err := json.MarshalIndent(cal, "", "  ")
	if err != nil {
		return cal, err
	}
	if err := os.WriteFile(outPath, b, 0o644); err != nil {
		return cal, err
	}
	SetCalendar(cal, outPath)
	return cal, nil
}

func normalizeFFTime(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	layouts := []string{
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"01-02-2006 3:04pm",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.Local().Format("2006-01-02 15:04")
		}
	}
	return s
}
