// One-shot: seed lab_open from data/lab_open_seed.json (API dump) after first persist deploy.
// Usage (from project root): go run ./scripts/seed-lab-open.go
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"smile/brain/internal/db"
)

func main() {
	cwd, _ := os.Getwd()
	root := cwd
	if filepath.Base(cwd) == "brain" {
		root = filepath.Dir(cwd)
	} else if _, err := os.Stat(filepath.Join(cwd, "JokerSmileBrain.mq4")); err != nil {
		// running from brain/cmd/...
		root = filepath.Clean(filepath.Join(cwd, "..", "..", ".."))
	}
	seedPath := filepath.Join(root, "data", "lab_open_seed.json")
	raw, err := os.ReadFile(seedPath)
	if err != nil {
		fmt.Println("no seed:", err)
		os.Exit(0)
	}
	var items []struct {
		ID      string  `json:"id"`
		Symbol  string  `json:"symbol"`
		Side    string  `json:"side"`
		Bucket  string  `json:"bucket"`
		Entry   float64 `json:"entry"`
		AgeMin  float64 `json:"age_min"`
		Explore bool    `json:"explore"`
		EntryTS string  `json:"entry_ts"`
		TPBps   float64 `json:"tp_bps"`
		SLBps   float64 `json:"sl_bps"`
		MaxHold float64 `json:"max_hold"`
		Feat    string  `json:"factors_json"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		panic(err)
	}
	d, err := db.Open(db.DefaultPath(root))
	if err != nil {
		panic(err)
	}
	defer d.Close()
	rows := make([]db.LabOpenRow, 0, len(items))
	for _, it := range items {
		ts := time.Now().Add(-time.Duration(it.AgeMin * float64(time.Minute)))
		if it.EntryTS != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, it.EntryTS); err == nil {
				ts = parsed
			} else if parsed, err := time.Parse(time.RFC3339, it.EntryTS); err == nil {
				ts = parsed
			}
		}
		tp, sl, hold := it.TPBps, it.SLBps, it.MaxHold
		if tp == 0 {
			tp = 18
		}
		if sl == 0 {
			sl = 14
		}
		if hold == 0 {
			hold = 90
		}
		rows = append(rows, db.LabOpenRow{
			ID: it.ID, Symbol: it.Symbol, Side: it.Side, Entry: it.Entry,
			EntryTS: ts.Format(time.RFC3339Nano),
			TPBps: tp, SLBps: sl, MaxHold: hold,
			Bucket: it.Bucket, FeatJSON: it.Feat, Explore: it.Explore,
		})
	}
	if err := d.ReplaceLabOpen(rows); err != nil {
		panic(err)
	}
	fmt.Printf("seeded %d lab_open rows\n", len(rows))
}
