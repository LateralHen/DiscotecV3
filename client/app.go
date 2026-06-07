package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
)

// configFile rispecchia il JSON su disco (snake_case).
type configFile struct {
	Station   string `json:"station"`
	ServerURL string `json:"server_url"`
	WSToken   string `json:"ws_token"`
}

// Config è la struct esposta a Svelte via Wails bindings.
// Senza json tag: Wails usa i nomi dei campi Go (PascalCase) in TypeScript.
type Config struct {
	Station   string
	ServerURL string
	WSToken   string
	Valid     bool
}

type App struct {
	ctx    context.Context
	config Config
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	exe, err := os.Executable()
	if err != nil {
		a.config = devConfig()
		return
	}
	a.config = readConfigFrom(filepath.Join(filepath.Dir(exe), "config.json"))
}

func (a *App) GetConfig() Config {
	return a.config
}

func readConfigFrom(path string) Config {
	data, err := os.ReadFile(path)
	if err != nil {
		return devConfig()
	}
	var f configFile
	if err := json.Unmarshal(data, &f); err != nil || f.Station == "" {
		return devConfig()
	}
	return Config{
		Station:   f.Station,
		ServerURL: f.ServerURL,
		WSToken:   f.WSToken,
		Valid:     true,
	}
}

func devConfig() Config {
	return Config{Station: "Dev", ServerURL: "http://localhost:8080", Valid: false}
}
