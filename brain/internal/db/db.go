package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type DB struct {
	sql *sql.DB
}

func DefaultPath(projectRoot string) string {
	return filepath.Join(projectRoot, "data", "smile.db")
}

func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1)
	if _, err := sqlDB.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;`); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("sqlite pragma: %w", err)
	}
	d := &DB{sql: sqlDB}
	if err := d.migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return d, nil
}

func (d *DB) Close() error { return d.sql.Close() }

func (d *DB) migrate() error {
	_, err := d.sql.Exec(`
CREATE TABLE IF NOT EXISTS decisions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts TEXT NOT NULL,
  event TEXT,
  strategy TEXT,
  symbol TEXT,
  confidence REAL,
  decision TEXT,
  reasons TEXT,
  explain_json TEXT,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS trades (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ticket INTEGER,
  symbol TEXT,
  side TEXT,
  lots REAL,
  open_price REAL,
  close_price REAL,
  profit REAL,
  open_time TEXT,
  close_time TEXT,
  strategy TEXT,
  comment TEXT,
  features_json TEXT,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_trades_ticket ON trades(ticket);

CREATE TABLE IF NOT EXISTS smile_episodes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts TEXT NOT NULL,
  symbol TEXT,
  side_taken TEXT,
  side_label TEXT,
  win INTEGER,
  profit_bps REAL,
  bucket TEXT,
  factors_json TEXT,
  source TEXT,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_episodes_ts ON smile_episodes(ts DESC);
CREATE INDEX IF NOT EXISTS idx_episodes_bucket ON smile_episodes(bucket);

CREATE TABLE IF NOT EXISTS smile_patterns (
  bucket TEXT PRIMARY KEY,
  side TEXT NOT NULL,
  n INTEGER DEFAULT 0,
  wins INTEGER DEFAULT 0,
  sum_bps REAL DEFAULT 0,
  hit REAL DEFAULT 0,
  expect_bps REAL DEFAULT 0,
  status TEXT DEFAULT 'lab',
  note TEXT,
  factors_json TEXT,
  promoted_at TEXT,
  updated_at TEXT,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_patterns_status ON smile_patterns(status);

CREATE TABLE IF NOT EXISTS equity_snapshots (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts TEXT NOT NULL,
  equity REAL,
  balance REAL,
  open_trades INTEGER
);

CREATE TABLE IF NOT EXISTS lab_open (
  id TEXT PRIMARY KEY,
  symbol TEXT NOT NULL,
  side TEXT NOT NULL,
  entry REAL NOT NULL,
  entry_ts TEXT NOT NULL,
  tp_bps REAL,
  sl_bps REAL,
  max_hold REAL,
  bucket TEXT,
  factors_json TEXT,
  explore INTEGER DEFAULT 1,
  updated_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS smile_symbol_base (
  symbol TEXT PRIMARY KEY,
  n INTEGER DEFAULT 0,
  wins INTEGER DEFAULT 0,
  ema_tp_points REAL DEFAULT 0,
  ema_sl_points REAL DEFAULT 0,
  ema_hold_min REAL DEFAULT 0,
  ema_win_bps REAL DEFAULT 0,
  ema_loss_bps REAL DEFAULT 0,
  updated_at TEXT
);
`)
	return err
}

// SymbolBase is a learned per-pair baseline for TP/SL/hold (EMA of outcomes).
type SymbolBase struct {
	Symbol      string  `json:"symbol"`
	N           int     `json:"n"`
	Wins        int     `json:"wins"`
	EmaTPPoints float64 `json:"ema_tp_points"`
	EmaSLPoints float64 `json:"ema_sl_points"`
	EmaHoldMin  float64 `json:"ema_hold_min"`
	EmaWinBps   float64 `json:"ema_win_bps"`
	EmaLossBps  float64 `json:"ema_loss_bps"`
	UpdatedAt   string  `json:"updated_at"`
}

func (d *DB) GetSymbolBase(symbol string) (*SymbolBase, error) {
	row := d.sql.QueryRow(`SELECT symbol,n,wins,ema_tp_points,ema_sl_points,ema_hold_min,ema_win_bps,ema_loss_bps,COALESCE(updated_at,'')
FROM smile_symbol_base WHERE symbol=?`, symbol)
	var b SymbolBase
	if err := row.Scan(&b.Symbol, &b.N, &b.Wins, &b.EmaTPPoints, &b.EmaSLPoints, &b.EmaHoldMin, &b.EmaWinBps, &b.EmaLossBps, &b.UpdatedAt); err != nil {
		return nil, err
	}
	return &b, nil
}

func (d *DB) UpsertSymbolBase(b SymbolBase) error {
	b.UpdatedAt = time.Now().Format(time.RFC3339)
	_, err := d.sql.Exec(`INSERT INTO smile_symbol_base(symbol,n,wins,ema_tp_points,ema_sl_points,ema_hold_min,ema_win_bps,ema_loss_bps,updated_at)
VALUES(?,?,?,?,?,?,?,?,?)
ON CONFLICT(symbol) DO UPDATE SET
 n=excluded.n, wins=excluded.wins,
 ema_tp_points=excluded.ema_tp_points, ema_sl_points=excluded.ema_sl_points,
 ema_hold_min=excluded.ema_hold_min, ema_win_bps=excluded.ema_win_bps,
 ema_loss_bps=excluded.ema_loss_bps, updated_at=excluded.updated_at`,
		b.Symbol, b.N, b.Wins, b.EmaTPPoints, b.EmaSLPoints, b.EmaHoldMin, b.EmaWinBps, b.EmaLossBps, b.UpdatedAt)
	return err
}

func (d *DB) ListSymbolBases(limit int) ([]SymbolBase, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := d.sql.Query(`SELECT symbol,n,wins,ema_tp_points,ema_sl_points,ema_hold_min,ema_win_bps,ema_loss_bps,COALESCE(updated_at,'')
FROM smile_symbol_base ORDER BY n DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SymbolBase{}
	for rows.Next() {
		var b SymbolBase
		if err := rows.Scan(&b.Symbol, &b.N, &b.Wins, &b.EmaTPPoints, &b.EmaSLPoints, &b.EmaHoldMin, &b.EmaWinBps, &b.EmaLossBps, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// LabOpenRow is a virtual explore position persisted across Brain restarts.
type LabOpenRow struct {
	ID        string
	Symbol    string
	Side      string
	Entry     float64
	EntryTS   string
	TPBps     float64
	SLBps     float64
	MaxHold   float64
	Bucket    string
	FeatJSON  string
	Explore   bool
}

func (d *DB) ListLabOpen() ([]LabOpenRow, error) {
	rows, err := d.sql.Query(`SELECT id,symbol,side,entry,entry_ts,tp_bps,sl_bps,max_hold,COALESCE(bucket,''),COALESCE(factors_json,''),explore
FROM lab_open ORDER BY entry_ts ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LabOpenRow{}
	for rows.Next() {
		var r LabOpenRow
		var explore int
		if err := rows.Scan(&r.ID, &r.Symbol, &r.Side, &r.Entry, &r.EntryTS, &r.TPBps, &r.SLBps, &r.MaxHold, &r.Bucket, &r.FeatJSON, &explore); err != nil {
			return nil, err
		}
		r.Explore = explore != 0
		out = append(out, r)
	}
	return out, nil
}

// ReplaceLabOpen rewrites the open-lab snapshot (full replace under a transaction).
func (d *DB) ReplaceLabOpen(rows []LabOpenRow) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM lab_open`); err != nil {
		return err
	}
	now := time.Now().Format(time.RFC3339)
	for _, r := range rows {
		explore := 0
		if r.Explore {
			explore = 1
		}
		if _, err := tx.Exec(`INSERT INTO lab_open(id,symbol,side,entry,entry_ts,tp_bps,sl_bps,max_hold,bucket,factors_json,explore,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
			r.ID, r.Symbol, r.Side, r.Entry, r.EntryTS, r.TPBps, r.SLBps, r.MaxHold, r.Bucket, r.FeatJSON, explore, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Prune keeps DB compact: rotate old episodes/decisions; keep patterns forever.
func (d *DB) Prune(maxEpisodes, maxDecisions int) error {
	if maxEpisodes <= 0 {
		maxEpisodes = 15000
	}
	if maxDecisions <= 0 {
		maxDecisions = 5000
	}
	_, _ = d.sql.Exec(`DELETE FROM smile_episodes WHERE id NOT IN (
  SELECT id FROM smile_episodes ORDER BY id DESC LIMIT ?)`, maxEpisodes)
	_, _ = d.sql.Exec(`DELETE FROM decisions WHERE id NOT IN (
  SELECT id FROM decisions ORDER BY id DESC LIMIT ?)`, maxDecisions)
	_, _ = d.sql.Exec(`DELETE FROM equity_snapshots WHERE id NOT IN (
  SELECT id FROM equity_snapshots ORDER BY id DESC LIMIT 2000)`)
	return nil
}

func (d *DB) InsertDecision(ts, event, strategy, symbol string, conf float64, decision, reasons string, explain []string) error {
	ej, _ := json.Marshal(explain)
	_, err := d.sql.Exec(`INSERT INTO decisions(ts,event,strategy,symbol,confidence,decision,reasons,explain_json)
VALUES(?,?,?,?,?,?,?,?)`, ts, event, strategy, symbol, conf, decision, reasons, string(ej))
	return err
}

func (d *DB) ListDecisions(limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := d.sql.Query(`SELECT ts,event,strategy,symbol,confidence,decision,reasons,explain_json
FROM decisions ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var ts, event, strategy, symbol, decision, reasons, ej string
		var conf float64
		if err := rows.Scan(&ts, &event, &strategy, &symbol, &conf, &decision, &reasons, &ej); err != nil {
			return nil, err
		}
		var explain []string
		_ = json.Unmarshal([]byte(ej), &explain)
		out = append(out, map[string]any{
			"ts": ts, "event": event, "strategy": strategy, "symbol": symbol,
			"confidence": conf, "decision": decision, "reasons": reasons, "explain": explain,
		})
	}
	return out, nil
}

func (d *DB) HasTradeTicket(ticket int) bool {
	var n int
	_ = d.sql.QueryRow(`SELECT COUNT(1) FROM trades WHERE ticket=?`, ticket).Scan(&n)
	return n > 0
}

func (d *DB) UpsertTrade(ticket int, symbol, side string, lots, openPrice, closePrice, profit float64, openTime, closeTime, strategy, comment, featuresJSON string) error {
	_, err := d.sql.Exec(`INSERT INTO trades(ticket,symbol,side,lots,open_price,close_price,profit,open_time,close_time,strategy,comment,features_json)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(ticket) DO UPDATE SET
  symbol=excluded.symbol, side=excluded.side, lots=excluded.lots,
  open_price=excluded.open_price, close_price=excluded.close_price, profit=excluded.profit,
  open_time=excluded.open_time, close_time=excluded.close_time,
  strategy=excluded.strategy, comment=excluded.comment,
  features_json=CASE WHEN excluded.features_json!='' THEN excluded.features_json ELSE trades.features_json END`,
		ticket, symbol, side, lots, openPrice, closePrice, profit, openTime, closeTime, strategy, comment, featuresJSON)
	return err
}

func (d *DB) ListTrades(limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := d.sql.Query(`SELECT ticket,symbol,side,lots,open_price,close_price,profit,open_time,close_time,strategy,comment,COALESCE(features_json,'')
FROM trades ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var ticket int
		var symbol, side, openTime, closeTime, strategy, comment, feats string
		var lots, openPrice, closePrice, profit float64
		if err := rows.Scan(&ticket, &symbol, &side, &lots, &openPrice, &closePrice, &profit, &openTime, &closeTime, &strategy, &comment, &feats); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"ticket": ticket, "symbol": symbol, "side": side, "lots": lots,
			"open_price": openPrice, "close_price": closePrice, "profit": profit,
			"open_time": openTime, "close_time": closeTime, "strategy": strategy,
			"comment": comment, "features_json": feats,
		})
	}
	return out, nil
}

func (d *DB) InsertEpisode(symbol, sideTaken, sideLabel string, win bool, profitBps float64, bucket, factorsJSON, source string) error {
	w := 0
	if win {
		w = 1
	}
	_, err := d.sql.Exec(`INSERT INTO smile_episodes(ts,symbol,side_taken,side_label,win,profit_bps,bucket,factors_json,source)
VALUES(?,?,?,?,?,?,?,?,?)`, time.Now().Format(time.RFC3339), symbol, sideTaken, sideLabel, w, profitBps, bucket, factorsJSON, source)
	return err
}

// EpisodeTrainRow is used to batch-train the deep MLP from lab outcomes.
type EpisodeTrainRow struct {
	SideLabel   string
	ProfitBps   float64
	FactorsJSON string
	Win         bool
	Source      string
}

func (d *DB) ListEpisodesForTrain(limit int) ([]EpisodeTrainRow, error) {
	if limit <= 0 {
		limit = 5000
	}
	rows, err := d.sql.Query(`SELECT side_label, profit_bps, COALESCE(factors_json,''), win, COALESCE(source,'')
FROM smile_episodes ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EpisodeTrainRow{}
	for rows.Next() {
		var r EpisodeTrainRow
		var win int
		if err := rows.Scan(&r.SideLabel, &r.ProfitBps, &r.FactorsJSON, &win, &r.Source); err != nil {
			return nil, err
		}
		r.Win = win != 0
		out = append(out, r)
	}
	return out, nil
}

type Pattern struct {
	Bucket      string  `json:"bucket"`
	Side        string  `json:"side"`
	N           int     `json:"n"`
	Wins        int     `json:"wins"`
	SumBps      float64 `json:"sum_bps"`
	Hit         float64 `json:"hit"`
	ExpectBps   float64 `json:"expect_bps"`
	Status      string  `json:"status"`
	Note        string  `json:"note"`
	FactorsJSON string  `json:"factors_json"`
	PromotedAt  string  `json:"promoted_at"`
	UpdatedAt   string  `json:"updated_at"`
}

func (d *DB) UpsertPatternLearn(bucket, side, factorsJSON string, win bool, profitBps float64) (*Pattern, error) {
	p, _ := d.GetPattern(bucket)
	if p == nil {
		p = &Pattern{Bucket: bucket, Side: side, Status: "lab", FactorsJSON: factorsJSON}
	}
	if p.Side == "" {
		p.Side = side
	}
	// If existing pattern side differs from learned correct side, keep majority via counts on same side only.
	if p.Side != side && p.N > 0 {
		// start/refresh alternate bucket key is preferred; here we only update matching side rows
		return p, nil
	}
	p.Side = side
	p.N++
	if win {
		p.Wins++
	}
	p.SumBps += profitBps
	if p.N > 0 {
		p.Hit = float64(p.Wins) / float64(p.N)
		p.ExpectBps = p.SumBps / float64(p.N)
	}
	if factorsJSON != "" {
		p.FactorsJSON = factorsJSON
	}
	p.UpdatedAt = time.Now().Format(time.RFC3339)
	_, err := d.sql.Exec(`INSERT INTO smile_patterns(bucket,side,n,wins,sum_bps,hit,expect_bps,status,note,factors_json,promoted_at,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(bucket) DO UPDATE SET
  side=excluded.side, n=excluded.n, wins=excluded.wins, sum_bps=excluded.sum_bps,
  hit=excluded.hit, expect_bps=excluded.expect_bps,
  factors_json=CASE WHEN excluded.factors_json!='' THEN excluded.factors_json ELSE smile_patterns.factors_json END,
  updated_at=excluded.updated_at`,
		p.Bucket, p.Side, p.N, p.Wins, p.SumBps, p.Hit, p.ExpectBps, p.Status, p.Note, p.FactorsJSON, p.PromotedAt, p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func (d *DB) GetPattern(bucket string) (*Pattern, error) {
	row := d.sql.QueryRow(`SELECT bucket,side,n,wins,sum_bps,hit,expect_bps,status,COALESCE(note,''),COALESCE(factors_json,''),COALESCE(promoted_at,''),COALESCE(updated_at,'')
FROM smile_patterns WHERE bucket=?`, bucket)
	var p Pattern
	if err := row.Scan(&p.Bucket, &p.Side, &p.N, &p.Wins, &p.SumBps, &p.Hit, &p.ExpectBps, &p.Status, &p.Note, &p.FactorsJSON, &p.PromotedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (d *DB) ListPatterns(limit int) ([]Pattern, error) {
	if limit <= 0 {
		limit = 200
	}
	// Only pair-scoped buckets: SYMBOL|factors|side (legacy factor|side hidden)
	rows, err := d.sql.Query(`SELECT bucket,side,n,wins,sum_bps,hit,expect_bps,status,COALESCE(note,''),COALESCE(factors_json,''),COALESCE(promoted_at,''),COALESCE(updated_at,'')
FROM smile_patterns
WHERE bucket LIKE '%|%|%'
ORDER BY
  CASE status WHEN 'live' THEN 0 WHEN 'candidate' THEN 1 ELSE 2 END,
  expect_bps DESC, n DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Pattern{}
	for rows.Next() {
		var p Pattern
		if err := rows.Scan(&p.Bucket, &p.Side, &p.N, &p.Wins, &p.SumBps, &p.Hit, &p.ExpectBps, &p.Status, &p.Note, &p.FactorsJSON, &p.PromotedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// PurgeLegacyPatterns removes pre–pair-scope rows (factor|side without SYMBOL).
func (d *DB) PurgeLegacyPatterns() (int64, error) {
	res, err := d.sql.Exec(`DELETE FROM smile_patterns WHERE bucket NOT LIKE '%|%|%'`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (d *DB) SetPatternStatus(bucket, status, note string) error {
	promoted := ""
	if status == "live" || status == "candidate" {
		promoted = time.Now().Format(time.RFC3339)
	}
	_, err := d.sql.Exec(`UPDATE smile_patterns SET status=?, note=?,
promoted_at=CASE WHEN ?!='' THEN ? ELSE promoted_at END,
updated_at=? WHERE bucket=?`,
		status, note, promoted, promoted, time.Now().Format(time.RFC3339), bucket)
	return err
}

func (d *DB) LivePatterns() ([]Pattern, error) {
	rows, err := d.sql.Query(`SELECT bucket,side,n,wins,sum_bps,hit,expect_bps,status,COALESCE(note,''),COALESCE(factors_json,''),COALESCE(promoted_at,''),COALESCE(updated_at,'')
FROM smile_patterns WHERE status='live' AND bucket LIKE '%|%|%' ORDER BY expect_bps DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Pattern{}
	for rows.Next() {
		var p Pattern
		if err := rows.Scan(&p.Bucket, &p.Side, &p.N, &p.Wins, &p.SumBps, &p.Hit, &p.ExpectBps, &p.Status, &p.Note, &p.FactorsJSON, &p.PromotedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (d *DB) EpisodeStats() map[string]any {
	var n, wins int
	var sum float64
	_ = d.sql.QueryRow(`SELECT COUNT(*), COALESCE(SUM(win),0), COALESCE(SUM(profit_bps),0) FROM smile_episodes`).Scan(&n, &wins, &sum)
	hit := 0.0
	if n > 0 {
		hit = float64(wins) / float64(n)
	}
	exp := 0.0
	if n > 0 {
		exp = sum / float64(n)
	}
	var patterns, live, cand int
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM smile_patterns`).Scan(&patterns)
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM smile_patterns WHERE status='live'`).Scan(&live)
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM smile_patterns WHERE status='candidate'`).Scan(&cand)
	return map[string]any{
		"episodes": n, "wins": wins, "hit": hit, "expect_bps": exp,
		"patterns": patterns, "live": live, "candidate": cand,
	}
}

func (d *DB) InsertEquity(equity, balance float64, openTrades int) error {
	_, err := d.sql.Exec(`INSERT INTO equity_snapshots(ts,equity,balance,open_trades) VALUES(?,?,?,?)`,
		time.Now().Format(time.RFC3339), equity, balance, openTrades)
	return err
}
