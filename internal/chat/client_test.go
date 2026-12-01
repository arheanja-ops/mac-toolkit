package chat

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCompleteSendsToolsAndParsesToolCalls(t *testing.T) {
	var body map[string]any
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path %q", r.URL.Path)
		}
		auth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"",
			"tool_calls":[{"id":"c1","type":"function","function":{"name":"memory","arguments":"{}"}}]}}]}`)
	}))
	defer srv.Close()

	c := &HTTPClient{BaseURL: srv.URL + "/v1", Model: "qwen2.5", HTTP: srv.Client()}
	msgs := []Message{{Role: "user", Content: "¿cómo va la memoria?"}}
	tools := []ToolDef{{Name: "memory", Description: "RAM", Params: map[string]any{"type": "object"}}}
	got, err := c.Complete(context.Background(), msgs, tools)
	if err != nil {
		t.Fatal(err)
	}
	if body["model"] != "qwen2.5" || len(body["messages"].([]any)) != 1 {
		t.Fatalf("body: %v", body)
	}
	fn := body["tools"].([]any)[0].(map[string]any)["function"].(map[string]any)
	if fn["name"] != "memory" {
		t.Fatalf("tool not sent: %v", fn)
	}
	if auth != "" {
		t.Fatal("no Authorization header without an API key")
	}
	if len(got.ToolCalls) != 1 || got.ToolCalls[0].Name != "memory" || got.ToolCalls[0].Args != "{}" || got.ToolCalls[0].ID != "c1" {
		t.Fatalf("tool calls: %+v", got.ToolCalls)
	}
}

func TestMessageRoundTripsOpenAIFormat(t *testing.T) {
	m := Message{Role: "assistant", ToolCalls: []ToolCall{{ID: "c1", Name: "cpu", Args: `{"x":1}`}}}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"type":"function"`) || !strings.Contains(string(raw), `"arguments":"{\"x\":1}"`) {
		t.Fatalf("wire format: %s", raw)
	}
	tool, _ := json.Marshal(Message{Role: "tool", ToolCallID: "c1", Name: "cpu", Content: "ok"})
	if !strings.Contains(string(tool), `"tool_call_id":"c1"`) {
		t.Fatalf("tool message: %s", tool)
	}
}

func TestCompleteRedactsKeyInErrors(t *testing.T) {
	const key = "gsk_secret_123"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			t.Errorf("missing bearer")
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"invalid key `+key+`"}`)
	}))
	defer srv.Close()

	c := &HTTPClient{BaseURL: srv.URL, APIKey: key, Model: "m", HTTP: srv.Client()}
	_, err := c.Complete(context.Background(), nil, nil)
	if err == nil || strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "401") {
		t.Fatalf("error must report 401 without the key: %v", err)
	}
}

func TestCompleteTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer srv.Close()

	c := &HTTPClient{BaseURL: srv.URL, Model: "m", HTTP: &http.Client{Timeout: 50 * time.Millisecond}}
	_, err := c.Complete(context.Background(), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "la IA no respondió") {
		t.Fatalf("want a timeout message, got %v", err)
	}
}

func TestCompleteRejectsEmptyChoices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"choices":[]}`)
	}))
	defer srv.Close()
	c := &HTTPClient{BaseURL: srv.URL, Model: "m", HTTP: srv.Client()}
	if _, err := c.Complete(context.Background(), nil, nil); err == nil {
		t.Fatal("empty choices must be an error")
	}
}

func TestCompleteRateLimitIsFriendly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":{"message":"Rate limit reached in organization org_secret_123"}}`)
	}))
	defer srv.Close()
	c := &HTTPClient{BaseURL: srv.URL, Model: "m", HTTP: srv.Client()}
	_, err := c.Complete(context.Background(), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "límite") || !strings.Contains(err.Error(), "7 s") || strings.Contains(err.Error(), "org_secret") {
		t.Fatalf("want a friendly rate-limit message without the body, got %v", err)
	}
}
