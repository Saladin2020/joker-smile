package api

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"smile/brain/internal/engine"
	"smile/brain/internal/store"
)

type Server struct {
	Eng *engine.Engine
	Mux *http.ServeMux
	Web http.FileSystem
}

func New(eng *engine.Engine, webFS http.FileSystem) *Server {
	s := &Server{Eng: eng, Mux: http.NewServeMux(), Web: webFS}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.Mux.HandleFunc("/api/health", s.handleHealth)
	s.Mux.HandleFunc("/api/status", s.handleStatus)
	s.Mux.HandleFunc("/api/market", s.handleMarket)
	s.Mux.HandleFunc("/api/symbol", s.handleSymbol)
	s.Mux.HandleFunc("/api/decisions", s.handleDecisions)
	s.Mux.HandleFunc("/api/trades", s.handleTrades)
	s.Mux.HandleFunc("/api/settings", s.handleSettings)
	s.Mux.HandleFunc("/api/lab", s.handleLab)
	s.Mux.HandleFunc("/api/lab/promote", s.handleLabPromote)
	s.Mux.HandleFunc("/api/lab/demote", s.handleLabDemote)
	s.Mux.HandleFunc("/api/mlp", s.handleMLP)
	s.Mux.HandleFunc("/api/mlp/train", s.handleMLPTrain)
	s.Mux.HandleFunc("/api/ping-ea", s.handlePingEA)
	s.Mux.HandleFunc("/api/test-trade", s.handleTestTrade)
	s.Mux.HandleFunc("/api/close-trade", s.handleCloseTrade)
	s.Mux.HandleFunc("/api/close-all", s.handleCloseAll)
	s.Mux.HandleFunc("/api/news", s.handleNews)
	s.Mux.HandleFunc("/api/news/refresh", s.handleNewsRefresh)
	s.Mux.HandleFunc("/api/charts", s.handleCharts)
	s.Mux.HandleFunc("/api/calendar", s.handleCalendar)
	s.Mux.HandleFunc("/api/backtest", s.handleBacktest)
	s.Mux.HandleFunc("/api/console", s.handleConsole)
	if s.Web != nil {
		s.Mux.Handle("/", http.FileServer(s.Web))
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	b, err := json.Marshal(sanitize(v))
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"encode_failed"}`))
		return
	}
	w.WriteHeader(code)
	_, _ = w.Write(b)
}

func sanitize(v any) any {
	switch t := v.(type) {
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return 0.0
		}
		return t
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = sanitize(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = sanitize(val)
		}
		return out
	default:
		return v
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	h := s.Eng.Health()
	h["brain"] = true
	writeJSON(w, 200, h)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Eng.StatusBundle())
}

func (s *Server) handleMarket(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Eng.Memory().View().Market)
}

func (s *Server) handleSymbol(w http.ResponseWriter, r *http.Request) {
	sym := r.URL.Query().Get("symbol")
	if sym == "" {
		writeJSON(w, 400, map[string]any{"error": "symbol required"})
		return
	}
	writeJSON(w, 200, s.Eng.SymbolDetail(sym))
}

func (s *Server) handleDecisions(w http.ResponseWriter, r *http.Request) {
	if s.Eng.DB() == nil {
		writeJSON(w, 200, []any{})
		return
	}
	list, err := s.Eng.DB().ListDecisions(100)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleTrades(w http.ResponseWriter, r *http.Request) {
	if s.Eng.DB() == nil {
		writeJSON(w, 200, []any{})
		return
	}
	list, err := s.Eng.DB().ListTrades(100)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, s.Eng.Settings())
	case http.MethodPost, http.MethodPatch:
		body, _ := io.ReadAll(r.Body)
		var patch map[string]any
		if err := json.Unmarshal(body, &patch); err != nil {
			writeJSON(w, 400, map[string]any{"error": "bad json"})
			return
		}
		st, err := s.Eng.PatchSettings(patch)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, 200, st)
	default:
		w.WriteHeader(405)
	}
}

func (s *Server) handleLab(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Eng.LabSnapshot())
}

func (s *Server) handleMLP(w http.ResponseWriter, r *http.Request) {
	h := s.Eng.Health()
	writeJSON(w, 200, h["mlp"])
}

func (s *Server) handleMLPTrain(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("confirm") != "1" {
		writeJSON(w, 400, map[string]any{"error": "confirm=1 required"})
		return
	}
	st := s.Eng.Settings()
	st.SmileMLPEnabled = true
	s.Eng.ForceTrainMLP(st)
	writeJSON(w, 200, map[string]any{"ok": true, "mlp": s.Eng.Health()["mlp"], "note": "training started in background"})
}

func (s *Server) handleLabPromote(w http.ResponseWriter, r *http.Request) {
	bucket := r.URL.Query().Get("bucket")
	force := r.URL.Query().Get("force") == "1"
	if bucket == "" {
		writeJSON(w, 400, map[string]any{"error": "bucket required"})
		return
	}
	out, err := s.Eng.PromotePattern(bucket, force)
	if err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleLabDemote(w http.ResponseWriter, r *http.Request) {
	bucket := r.URL.Query().Get("bucket")
	if bucket == "" {
		writeJSON(w, 400, map[string]any{"error": "bucket required"})
		return
	}
	out, err := s.Eng.DemotePattern(bucket)
	if err != nil {
		writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) ipcDir() string {
	h := s.Eng.Health()
	ipc, _ := h["ipc"].(string)
	return ipc
}

func (s *Server) handlePingEA(w http.ResponseWriter, r *http.Request) {
	sig := store.Signal{
		Seq: s.Eng.Memory().NextSeq(), TS: time.Now().Format(time.RFC3339),
		Action: "ping", Strategy: "ping", Reasons: "dashboard ping",
	}
	_ = store.WriteJSONFile(filepath.Join(s.ipcDir(), "signal.json"), sig)
	s.Eng.Memory().SetSignal(sig)
	writeJSON(w, 200, map[string]any{"ok": true, "signal": sig})
}

func (s *Server) handleTestTrade(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("confirm") != "1" {
		writeJSON(w, 400, map[string]any{"error": "confirm=1 required"})
		return
	}
	st := s.Eng.Settings()
	if !st.AllowTestTrade {
		writeJSON(w, 403, map[string]any{"error": "test trade disabled"})
		return
	}
	side := r.URL.Query().Get("side")
	if side != "buy" && side != "sell" {
		side = "buy"
	}
	v := s.Eng.Memory().View()
	sym := ""
	if len(v.Market.Symbols) > 0 {
		sym = v.Market.Symbols[0].Symbol
	}
	if sym == "" {
		writeJSON(w, 400, map[string]any{"error": "no symbol"})
		return
	}
	action := side
	if st.PaperMode {
		action = "paper"
	}
	sig := store.Signal{
		Seq: s.Eng.Memory().NextSeq(), TS: time.Now().Format(time.RFC3339),
		Action: action, Symbol: sym, Strategy: "test", Confidence: 1,
		Reasons: "dashboard test", SLPoints: st.SmileSLPoints, TPPoints: st.SmileTPPoints,
		RiskScale: 0.25,
	}
	_ = store.WriteJSONFile(filepath.Join(s.ipcDir(), "signal.json"), sig)
	s.Eng.Memory().SetSignal(sig)
	writeJSON(w, 200, map[string]any{"ok": true, "signal": sig})
}

func (s *Server) writeCloseSignal(sig store.Signal) store.Signal {
	sig.Seq = s.Eng.Memory().NextSeq()
	sig.TS = time.Now().Format(time.RFC3339)
	if sig.Confidence <= 0 {
		sig.Confidence = 1
	}
	_ = store.WriteJSONFile(filepath.Join(s.ipcDir(), "signal.json"), sig)
	s.Eng.Memory().SetSignal(sig)
	s.Eng.NoteManualClose(sig)
	return sig
}

func (s *Server) handleCloseTrade(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("confirm") != "1" {
		writeJSON(w, 400, map[string]any{"error": "confirm=1 required"})
		return
	}
	ticket, _ := strconv.Atoi(r.URL.Query().Get("ticket"))
	if ticket <= 0 {
		writeJSON(w, 400, map[string]any{"error": "ticket required"})
		return
	}
	symbol := r.URL.Query().Get("symbol")
	sig := s.writeCloseSignal(store.Signal{
		Action: "close", Symbol: symbol, Ticket: ticket,
		Strategy: "manual_close", Reasons: "dashboard manual close (no auto reason)",
		Explain: []string{"exit=manual", "source=dashboard", fmt.Sprintf("ticket=%d", ticket)},
	})
	writeJSON(w, 200, map[string]any{"ok": true, "signal": sig})
}

func (s *Server) handleCloseAll(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("confirm") != "1" {
		writeJSON(w, 400, map[string]any{"error": "confirm=1 required"})
		return
	}
	sig := s.writeCloseSignal(store.Signal{
		Action: "flatten", Strategy: "manual_close",
		Reasons: "dashboard close all (manual flatten)",
		Explain: []string{"exit=manual", "source=dashboard", "action=flatten"},
	})
	writeJSON(w, 200, map[string]any{"ok": true, "signal": sig})
}

func (s *Server) handleCharts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Eng.ChartsOverview())
}

func (s *Server) handleCalendar(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	year, month := now.Year(), int(now.Month())
	if y := r.URL.Query().Get("year"); y != "" {
		if n, err := strconv.Atoi(y); err == nil {
			year = n
		}
	}
	if m := r.URL.Query().Get("month"); m != "" {
		if n, err := strconv.Atoi(m); err == nil {
			month = n
		}
	}
	writeJSON(w, 200, s.Eng.CalendarBundle(year, month))
}

func (s *Server) handleNews(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Eng.NewsSnapshot())
}

func (s *Server) handleNewsRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.URL.Query().Get("confirm") != "1" {
		writeJSON(w, 400, map[string]any{"error": "POST or confirm=1 required"})
		return
	}
	out, err := s.Eng.RefreshNews()
	if err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) handleBacktest(w http.ResponseWriter, r *http.Request) {
	run := r.URL.Query().Get("run") == "1"
	if !run {
		writeJSON(w, 200, s.Eng.BacktestStatus())
		return
	}
	if r.URL.Query().Get("confirm") != "1" {
		writeJSON(w, 400, map[string]any{"error": "confirm=1 required to run backtest"})
		return
	}
	train := r.URL.Query().Get("train") != "0" // default: train MLP after
	writeJSON(w, 200, s.Eng.StartHistoryBacktest(train))
}

func (s *Server) handleConsole(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	writeJSON(w, 200, s.Eng.ConsoleSnapshot(limit))
}
