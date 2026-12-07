package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"smile/brain/internal/api"
	"smile/brain/internal/db"
	"smile/brain/internal/engine"
	"smile/brain/internal/ml"
	"smile/brain/internal/news"
	"smile/brain/internal/store"
)

//go:embed web/*
var webEmbed embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8081", "dashboard listen address")
	common := flag.String("common", defaultCommonFiles(), "MT4 Common\\Files directory")
	project := flag.String("project", defaultProjectRoot(), "joker-smile project root")
	allowTrade := flag.Bool("allow-trade", true, "allow brain to emit buy/sell")
	evalMs := flag.Int("eval-ms", 3000, "brain evaluation interval ms")
	flag.Parse()

	_ = os.MkdirAll(filepath.Join(*project, "shared"), 0o755)
	_ = os.MkdirAll(filepath.Join(*project, "logs"), 0o755)
	_ = os.MkdirAll(filepath.Join(*project, "data", "ml"), 0o755)

	paths := store.DefaultPaths(*common, filepath.Join(*project, "shared"))
	log.Printf("IPC data dir: %s", paths.DataDir)

	sqlDB, err := db.Open(db.DefaultPath(*project))
	if err != nil {
		log.Fatalf("sqlite: %v", err)
	}
	defer sqlDB.Close()
	log.Printf("sqlite: %s", db.DefaultPath(*project))

	mem := store.NewMemory()
	model := ml.NewStub()
	modelPath := filepath.Join(*project, "data", "ml", "model.json")
	if err := model.Load(modelPath); err != nil {
		log.Printf("ml model load: %v (using prior)", err)
	}
	mlpPath := filepath.Join(*project, "data", "ml", "mlp.json")

	eng := engine.New(engine.Config{
		Paths:       paths,
		ProjectRoot: *project,
		EvalEvery:   time.Duration(*evalMs) * time.Millisecond,
		AllowTrade:  *allowTrade,
	}, mem, model)
	eng.SetDB(sqlDB)
	eng.SetModelPath(modelPath)
	eng.SetMLPPath(mlpPath)
	if err := eng.MLP().Load(mlpPath); err != nil {
		log.Printf("mlp load: %v (fresh deep net)", err)
	} else {
		info := eng.MLP().Info()
		log.Printf("mlp loaded: samples=%d epochs=%d acc=%.3f arch=%s", info.Samples, info.Epochs, info.LastAcc, info.Arch)
	}

	settingsPath := filepath.Join(*project, "data", "settings.json")
	if err := eng.LoadSettingsFile(settingsPath); err != nil {
		log.Printf("settings: using defaults (%v)", err)
	} else {
		log.Printf("settings loaded: %s", settingsPath)
	}

	if p, err := news.TryLoad(*project); err != nil {
		log.Printf("news calendar: none (%v) — will fetch", err)
	} else {
		log.Printf("news calendar loaded: %s (%d events)", p, news.Count())
	}
	go func() {
		if _, err := eng.RefreshNews(); err != nil {
			log.Printf("news fetch on boot: %v", err)
		}
	}()

	eng.Start()
	defer eng.Stop()

	webRoot, err := fs.Sub(webEmbed, "web")
	if err != nil {
		log.Fatal(err)
	}
	srv := api.New(eng, http.FS(webRoot))
	log.Printf("Joker Smile Brain → http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.Mux))
}

func defaultProjectRoot() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "."
	}
	if filepath.Base(cwd) == "brain" {
		return filepath.Dir(cwd)
	}
	if _, err := os.Stat(filepath.Join(cwd, "JokerSmileBrain.mq4")); err == nil {
		return cwd
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(cwd), "JokerSmileBrain.mq4")); err == nil {
		return filepath.Dir(cwd)
	}
	return cwd
}

func defaultCommonFiles() string {
	home, err := os.UserConfigDir()
	if err != nil {
		home = os.Getenv("APPDATA")
	}
	return filepath.Join(home, "MetaQuotes", "Terminal", "Common", "Files")
}
