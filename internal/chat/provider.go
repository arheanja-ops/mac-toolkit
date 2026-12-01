package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Environment knobs. GROQ_* are the same variables the doctor uses.
const (
	envProvider    = "MAC_TOOLKIT_CHAT_PROVIDER" // auto | ollama | groq
	envOllamaHost  = "OLLAMA_HOST"
	envOllamaModel = "OLLAMA_MODEL"
	envGroqKey     = "GROQ_API_KEY"
	envGroqModel   = "GROQ_MODEL"
	envGroqBaseURL = "GROQ_BASE_URL"

	defaultOllamaHost  = "http://localhost:11434"
	defaultOllamaModel = "qwen2.5"
	defaultGroqModel   = "openai/gpt-oss-20b"
	defaultGroqBaseURL = "https://api.groq.com/openai/v1"

	// AICallTimeout bounds one call to the model (local Ollama can be slow).
	AICallTimeout = 30 * time.Second
	probeTimeout  = time.Second
)

// ErrNoProvider means neither Ollama nor Groq is available.
var ErrNoProvider = errors.New("no hay motor de IA disponible: arranca Ollama (`ollama serve` y `ollama pull qwen2.5`) o exporta GROQ_API_KEY=…")

// Provider is the engine the chat talks to. Remote providers only ever see
// aggregated, redacted data.
type Provider struct {
	Name   string // "ollama" | "groq"
	Model  string
	Remote bool
	Client Completer
}

// Label is the engine line of the chat header.
func (p Provider) Label() string {
	if p.Remote {
		return p.Name + " · " + p.Model + " · solo agregados"
	}
	return p.Name + " · " + p.Model
}

// SelectProvider picks the engine: Ollama when it answers and has the model,
// else Groq when a key is set, else ErrNoProvider. MAC_TOOLKIT_CHAT_PROVIDER
// forces one of them. probe is used only for the Ollama check.
func SelectProvider(ctx context.Context, env func(string) string, probe *http.Client) (Provider, error) {
	get := func(k, def string) string {
		if v := strings.TrimSpace(env(k)); v != "" {
			return v
		}
		return def
	}
	mode := strings.ToLower(get(envProvider, "auto"))
	if mode != "auto" && mode != "ollama" && mode != "groq" {
		return Provider{}, fmt.Errorf("%s=%q no es válido: usa auto, ollama o groq", envProvider, mode)
	}
	if mode != "groq" {
		host := strings.TrimRight(get(envOllamaHost, defaultOllamaHost), "/")
		if !strings.Contains(host, "://") {
			host = "http://" + host
		}
		want := get(envOllamaModel, defaultOllamaModel)
		model, up := probeOllama(ctx, probe, host, want)
		if model != "" {
			return Provider{Name: "ollama", Model: model,
				Client: &HTTPClient{BaseURL: host + "/v1", Model: model, HTTP: &http.Client{Timeout: AICallTimeout}}}, nil
		}
		if mode == "ollama" {
			if up {
				return Provider{}, fmt.Errorf("Ollama no tiene el modelo %s: ejecuta `ollama pull %s`", want, want)
			}
			return Provider{}, fmt.Errorf("Ollama no responde en %s: ejecuta `ollama serve`", host)
		}
	}
	key := strings.TrimSpace(env(envGroqKey))
	if key == "" {
		if mode == "groq" {
			return Provider{}, fmt.Errorf("falta GROQ_API_KEY: exporta GROQ_API_KEY=… para usar Groq")
		}
		return Provider{}, ErrNoProvider
	}
	model := get(envGroqModel, defaultGroqModel)
	return Provider{Name: "groq", Model: model, Remote: true,
		Client: &HTTPClient{BaseURL: get(envGroqBaseURL, defaultGroqBaseURL), APIKey: key, Model: model,
			HTTP: &http.Client{Timeout: AICallTimeout}}}, nil
}

// probeOllama asks GET /api/tags (1 s budget). It returns the installed model
// name that starts with want ("qwen2.5" accepts "qwen2.5:latest") and whether
// Ollama answered at all.
func probeOllama(ctx context.Context, hc *http.Client, host, want string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, host+"/api/tags", nil)
	if err != nil {
		return "", false
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		return "", true
	}
	for _, m := range tags.Models {
		if m.Name == want || strings.HasPrefix(m.Name, want+":") {
			return m.Name, true
		}
	}
	return "", true
}
