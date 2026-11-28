package chat

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeOllama(t *testing.T, models string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"models":[`+models+`]}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestSelectPrefersOllama(t *testing.T) {
	srv := fakeOllama(t, `{"name":"llama3:8b"},{"name":"qwen2.5:latest"}`)
	p, err := SelectProvider(context.Background(), envOf(map[string]string{"OLLAMA_HOST": srv.URL, "GROQ_API_KEY": "k"}), srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "ollama" || p.Remote || p.Model != "qwen2.5:latest" || p.Label() != "ollama · qwen2.5:latest" {
		t.Fatalf("got %+v (%s)", p, p.Label())
	}
	c, ok := p.Client.(*HTTPClient)
	if !ok || c.BaseURL != srv.URL+"/v1" || c.APIKey != "" {
		t.Fatalf("ollama client: %+v", p.Client)
	}
}

func TestSelectFallsBackToGroq(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	url := down.URL
	down.Close()
	p, err := SelectProvider(context.Background(), envOf(map[string]string{"OLLAMA_HOST": url, "GROQ_API_KEY": "k"}), http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "groq" || !p.Remote || p.Model != "openai/gpt-oss-20b" {
		t.Fatalf("got %+v", p)
	}
	if !strings.Contains(p.Label(), "solo agregados") {
		t.Fatalf("label %q", p.Label())
	}
}

func TestSelectNone(t *testing.T) {
	srv := fakeOllama(t, `{"name":"llama3:8b"}`)
	_, err := SelectProvider(context.Background(), envOf(map[string]string{"OLLAMA_HOST": srv.URL}), srv.Client())
	if !errors.Is(err, ErrNoProvider) || !strings.Contains(err.Error(), "ollama serve") || !strings.Contains(err.Error(), "GROQ_API_KEY") {
		t.Fatalf("want ErrNoProvider with instructions, got %v", err)
	}
}

func TestOllamaWithoutModel(t *testing.T) {
	srv := fakeOllama(t, `{"name":"llama3:8b"}`)
	_, err := SelectProvider(context.Background(), envOf(map[string]string{
		"OLLAMA_HOST": srv.URL, "MAC_TOOLKIT_CHAT_PROVIDER": "ollama", "GROQ_API_KEY": "k",
	}), srv.Client())
	if err == nil || !strings.Contains(err.Error(), "ollama pull qwen2.5") {
		t.Fatalf("want pull hint, got %v", err)
	}
}

func TestGroqModeSkipsOllama(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("groq mode must not probe ollama")
	}))
	defer srv.Close()
	p, err := SelectProvider(context.Background(), envOf(map[string]string{
		"OLLAMA_HOST": srv.URL, "MAC_TOOLKIT_CHAT_PROVIDER": "groq", "GROQ_API_KEY": "k", "GROQ_MODEL": "otro",
	}), srv.Client())
	if err != nil || p.Name != "groq" || p.Model != "otro" {
		t.Fatalf("got %+v %v", p, err)
	}
	if _, err := SelectProvider(context.Background(), envOf(map[string]string{"MAC_TOOLKIT_CHAT_PROVIDER": "nada"}), srv.Client()); err == nil {
		t.Fatal("unknown provider must be an error")
	}
}
