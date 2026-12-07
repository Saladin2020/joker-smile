package engine

import (
	"fmt"
	"log"
	"path/filepath"
	"time"

	"smile/brain/internal/news"
)

func (e *Engine) newsPath() string {
	root := e.cfg.ProjectRoot
	if root == "" {
		root = "."
	}
	return filepath.Join(root, "data", "news_calendar.json")
}

// RefreshNews downloads FF calendar into data/news_calendar.json and hot-loads it.
func (e *Engine) RefreshNews() (map[string]any, error) {
	out := e.newsPath()
	cal, err := news.FetchAndSave("", out)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	e.lastNewsFetch = time.Now()
	e.mu.Unlock()
	log.Printf("smile news: fetched %d events → %s", len(cal.Events), out)
	e.LogConsole("news", "ok", "news_refresh",
		fmt.Sprintf("%d events → calendar", len(cal.Events)), "",
		map[string]any{"path": out, "count": len(cal.Events)})
	return news.Snapshot(100), nil
}

func (e *Engine) NewsSnapshot() map[string]any {
	return news.Snapshot(100)
}

func (e *Engine) maybeRefreshNews(st Settings) {
	if !st.SmileNewsAutoFetch {
		return
	}
	every := time.Duration(st.SmileNewsFetchHours) * time.Hour
	if every <= 0 {
		every = 6 * time.Hour
	}
	e.mu.Lock()
	last := e.lastNewsFetch
	busy := e.newsFetching
	e.mu.Unlock()
	if busy {
		return
	}
	need := last.IsZero() || time.Since(last) >= every || news.Count() == 0
	if !need {
		return
	}
	e.mu.Lock()
	e.newsFetching = true
	e.mu.Unlock()
	go func() {
		defer func() {
			e.mu.Lock()
			e.newsFetching = false
			e.mu.Unlock()
		}()
		if _, err := e.RefreshNews(); err != nil {
			log.Printf("smile news refresh: %v", err)
		}
	}()
}
