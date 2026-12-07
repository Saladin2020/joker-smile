package news

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Event struct {
	Time     string `json:"time"`
	Currency string `json:"currency"`
	Title    string `json:"title"`
	Impact   string `json:"impact"` // high|medium|low
	Forecast string `json:"forecast,omitempty"`
	Previous string `json:"previous,omitempty"`
	Actual   string `json:"actual,omitempty"`
}

type Calendar struct {
	Events []Event `json:"events"`
}

var (
	mu   sync.RWMutex
	cal  Calendar
	path string
)

func Load(p string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	var c Calendar
	if err := json.Unmarshal(b, &c); err != nil {
		return err
	}
	mu.Lock()
	cal = c
	path = p
	mu.Unlock()
	return nil
}

// TryLoad looks for a calendar next to Smile or the sibling Multi-Brain project.
func TryLoad(projectRoot string) (string, error) {
	cands := []string{
		filepath.Join(projectRoot, "data", "news_calendar.json"),
		filepath.Join(projectRoot, "..", "joker", "data", "news_calendar.json"),
		filepath.Join(projectRoot, "..", "joker", "brain", "data", "news_calendar.json"),
	}
	var last error
	for _, p := range cands {
		if err := Load(p); err == nil {
			return p, nil
		} else {
			last = err
		}
	}
	return "", last
}

func CurrenciesFromSymbol(sym string) []string {
	s := strings.ToUpper(sym)
	s = strings.TrimSuffix(s, "M")
	s = strings.TrimSuffix(s, ".R")
	if len(s) < 6 {
		return nil
	}
	return []string{s[:3], s[3:6]}
}

func parseTime(s string) (time.Time, error) {
	layouts := []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04"}
	var err error
	for _, l := range layouts {
		var t time.Time
		t, err = time.ParseInLocation(l, s, time.Local)
		if err == nil {
			return t, nil
		}
	}
	return time.Time{}, err
}

// NearScore returns 0..1 how close now is to a high-impact event for the symbol's currencies.
// windowMinutes default 60: score = 1 at event, ~0 at edge of window.
func NearScore(symbol string, now time.Time, windowMinutes float64) float64 {
	if windowMinutes <= 0 {
		windowMinutes = 60
	}
	curs := CurrenciesFromSymbol(symbol)
	allow := map[string]bool{}
	for _, c := range curs {
		allow[c] = true
	}
	mu.RLock()
	events := cal.Events
	mu.RUnlock()
	best := 0.0
	for _, e := range events {
		imp := strings.ToLower(e.Impact)
		if imp != "high" && imp != "medium" {
			continue
		}
		cur := strings.ToUpper(e.Currency)
		if len(allow) > 0 && !allow[cur] {
			continue
		}
		t, err := parseTime(e.Time)
		if err != nil {
			continue
		}
		abs := math.Abs(t.Sub(now).Minutes())
		if abs > windowMinutes {
			continue
		}
		w := 1.0
		if imp == "medium" {
			w = 0.55
		}
		score := (1.0 - abs/windowMinutes) * w
		if score > best {
			best = score
		}
	}
	return best
}

func LoadedPath() string {
	mu.RLock()
	defer mu.RUnlock()
	return path
}

func SetCalendar(c Calendar, p string) {
	mu.Lock()
	cal = c
	if p != "" {
		path = p
	}
	mu.Unlock()
}

func Count() int {
	mu.RLock()
	defer mu.RUnlock()
	return len(cal.Events)
}

// Snapshot returns calendar metadata + upcoming/recent events for the UI.
func Snapshot(limit int) map[string]any {
	if limit <= 0 {
		limit = 80
	}
	mu.RLock()
	events := append([]Event(nil), cal.Events...)
	p := path
	mu.RUnlock()
	now := time.Now()
	type row struct {
		Event
		Minutes float64 `json:"minutes"`
		Near    float64 `json:"near"`
	}
	upcoming := []row{}
	for _, e := range events {
		t, err := parseTime(e.Time)
		if err != nil {
			continue
		}
		mins := t.Sub(now).Minutes()
		// keep from -90m to +36h for dashboard
		if mins < -90 || mins > 36*60 {
			continue
		}
		near := 0.0
		abs := math.Abs(mins)
		if abs <= 60 {
			w := 1.0
			if strings.ToLower(e.Impact) == "medium" {
				w = 0.55
			} else if strings.ToLower(e.Impact) == "low" {
				w = 0.25
			}
			near = (1.0 - abs/60.0) * w
		}
		upcoming = append(upcoming, row{Event: e, Minutes: mins, Near: near})
	}
	// sort by absolute closeness then time
	for i := 0; i < len(upcoming); i++ {
		for j := i + 1; j < len(upcoming); j++ {
			ai, aj := math.Abs(upcoming[i].Minutes), math.Abs(upcoming[j].Minutes)
			if aj < ai || (aj == ai && upcoming[j].Minutes < upcoming[i].Minutes) {
				upcoming[i], upcoming[j] = upcoming[j], upcoming[i]
			}
		}
	}
	if len(upcoming) > limit {
		upcoming = upcoming[:limit]
	}
	highNear := 0
	for _, r := range upcoming {
		if strings.EqualFold(r.Impact, "high") && math.Abs(r.Minutes) <= 60 {
			highNear++
		}
	}
	return map[string]any{
		"ok":           true,
		"path":         p,
		"total":        len(events),
		"showing":      len(upcoming),
		"high_near_1h": highNear,
		"events":       upcoming,
		"feed":         DefaultFeedURL,
		"updated_at":   time.Now().Format(time.RFC3339),
	}
}

func DefaultPath(projectRoot string) string {
	return filepath.Join(projectRoot, "data", "news_calendar.json")
}
