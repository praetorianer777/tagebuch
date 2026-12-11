// Package config reads the server settings from the environment.
package config

import (
	"fmt"
	"path/filepath"
	"strconv"
)

// Config holds every setting of the server.
type Config struct {
	DataDir     string
	ListenAddr  string
	MaxUploadMB int

	// AdminUser and AdminPassword create the first account; they are not
	// used once any account exists.
	AdminUser     string
	AdminPassword string

	// STTURL is the base URL of an OpenAI-compatible transcription service
	// (speaches, LocalAI, OpenAI itself); /v1/audio/transcriptions is appended.
	STTURL      string
	STTModel    string
	STTKey      string
	STTLanguage string

	OllamaURL string
	LLMModel  string
}

// FromEnv builds the configuration from getenv, filling in defaults.
func FromEnv(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	c := Config{
		DataDir:    get("TAGEBUCH_DATA_DIR", "./data"),
		ListenAddr: get("TAGEBUCH_LISTEN_ADDR", ":8093"),
		AdminUser:  get("TAGEBUCH_ADMIN_USER", "admin"),
		// TAGEBUCH_PASSWORD is what the single-account version used.
		AdminPassword: get("TAGEBUCH_ADMIN_PASSWORD", getenv("TAGEBUCH_PASSWORD")),
		STTURL:        get("TAGEBUCH_STT_URL", "http://localhost:8000"),
		STTModel:      get("TAGEBUCH_STT_MODEL", "deepdml/faster-whisper-large-v3-turbo-ct2"),
		STTKey:        getenv("TAGEBUCH_STT_KEY"),
		STTLanguage:   get("TAGEBUCH_STT_LANGUAGE", "de"),
		OllamaURL:     get("TAGEBUCH_OLLAMA_URL", "http://localhost:11434"),
		LLMModel:      get("TAGEBUCH_LLM_MODEL", "qwen3.5:4b"),
	}
	mb, err := strconv.Atoi(get("TAGEBUCH_MAX_UPLOAD_MB", "200"))
	if err != nil || mb <= 0 {
		return c, fmt.Errorf("TAGEBUCH_MAX_UPLOAD_MB: want a positive number, got %q", getenv("TAGEBUCH_MAX_UPLOAD_MB"))
	}
	c.MaxUploadMB = mb
	return c, nil
}

// DBPath is the SQLite database inside the data directory.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "tagebuch.db") }

// JournalDir holds the recordings and the Markdown files of confirmed entries.
func (c Config) JournalDir() string { return filepath.Join(c.DataDir, "journal") }
