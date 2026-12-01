// Package chat is the in-toolkit assistant: an agent loop over an
// OpenAI-compatible chat API (local Ollama or Groq) with the toolkit's own
// read tools and human-gated actions.
package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
)

// Message is one entry of the conversation in the OpenAI chat format.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// ToolCall is a tool the model asked to run, with its raw JSON arguments.
type ToolCall struct {
	ID   string
	Name string
	Args string
}

type wireToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// MarshalJSON writes the OpenAI shape {"id","type":"function","function":{…}}.
func (c ToolCall) MarshalJSON() ([]byte, error) {
	w := wireToolCall{ID: c.ID, Type: "function"}
	w.Function.Name, w.Function.Arguments = c.Name, c.Args
	return json.Marshal(w)
}

// UnmarshalJSON reads the OpenAI shape. Empty arguments become "{}".
func (c *ToolCall) UnmarshalJSON(b []byte) error {
	var w wireToolCall
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	c.ID, c.Name, c.Args = w.ID, w.Function.Name, w.Function.Arguments
	if strings.TrimSpace(c.Args) == "" {
		c.Args = "{}"
	}
	return nil
}

// ToolDef describes a tool offered to the model; Params is a JSON schema.
type ToolDef struct {
	Name        string
	Description string
	Params      map[string]any
}

// Completer is one chat completion. The agent loop only depends on this, so
// tests drive it with a fake and never call a real AI.
type Completer interface {
	Complete(ctx context.Context, msgs []Message, tools []ToolDef) (Message, error)
}

// HTTPClient implements Completer against POST <BaseURL>/chat/completions.
// The same client serves Ollama (BaseURL http://localhost:11434/v1, no key)
// and Groq (BaseURL https://api.groq.com/openai/v1, Bearer key).
type HTTPClient struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
}

type wireTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	} `json:"function"`
}

type request struct {
	Model       string     `json:"model"`
	Messages    []Message  `json:"messages"`
	Tools       []wireTool `json:"tools,omitempty"`
	Temperature float64    `json:"temperature"`
}

type response struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
}

// Complete sends the conversation and the tools and returns the model's reply
// (text, tool calls or both). Errors never contain the API key.
func (c *HTTPClient) Complete(ctx context.Context, msgs []Message, tools []ToolDef) (Message, error) {
	if msgs == nil {
		msgs = []Message{}
	}
	req := request{Model: c.Model, Messages: msgs, Temperature: 0.2}
	for _, t := range tools {
		var w wireTool
		w.Type = "function"
		w.Function.Name, w.Function.Description, w.Function.Parameters = t.Name, t.Description, t.Params
		req.Tools = append(req.Tools, w)
	}
	body, err := json.Marshal(req)
	if err != nil {
		return Message{}, c.redactf("chat: %v", err)
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Message{}, c.redactf("chat: %v", err)
	}
	hreq.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		hreq.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(hreq)
	if err != nil {
		if isTimeout(err) {
			return Message{}, errors.New("la IA no respondió a tiempo; prueba de nuevo o con otro motor")
		}
		return Message{}, c.redactf("chat: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		if isTimeout(err) {
			return Message{}, errors.New("la IA no respondió a tiempo; prueba de nuevo o con otro motor")
		}
		return Message{}, c.redactf("chat: %v", err)
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Message{}, rateLimitError(resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode != http.StatusOK {
		return Message{}, c.redactf("chat: status %d: %s", resp.StatusCode, clip(string(raw), 200))
	}
	var r response
	if err := json.Unmarshal(raw, &r); err != nil {
		return Message{}, c.redactf("chat: respuesta inválida: %v", err)
	}
	if len(r.Choices) == 0 {
		return Message{}, errors.New("chat: la IA devolvió una respuesta vacía")
	}
	return r.Choices[0].Message, nil
}

// rateLimitError explains a 429 without the provider's body (it names the
// account). Groq's free tier caps tokens per minute.
func rateLimitError(retryAfter string) error {
	wait := "un minuto"
	if n, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && n > 0 {
		wait = fmt.Sprintf("%d s", n)
	}
	return fmt.Errorf("el motor de IA alcanzó su límite de uso por minuto; espera %s y vuelve a preguntar (o usa /limpiar para enviar menos contexto)", wait)
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// redactf formats an error and masks every occurrence of the API key.
func (c *HTTPClient) redactf(format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	if c.APIKey != "" {
		msg = strings.ReplaceAll(msg, c.APIKey, "[REDACTED]")
	}
	return errors.New(msg)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
