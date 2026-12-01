package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"strings"

	"github.com/arheanja-ops/mac-toolkit/internal/core"
)

const (
	// maxToolsPerTurn bounds the tools the model may run in one turn.
	maxToolsPerTurn = 6
	// historyKeep bounds the non-system messages sent back to the model.
	historyKeep = 20
)

// toolLabels name what a read tool consults, for the "· consultando …" lines.
var toolLabels = map[string]string{
	"memory": "memoria", "cpu": "CPU", "processes": "procesos", "battery": "batería",
	"system": "el equipo", "network": "la red", "analyze": "el disco (puede tardar)",
	"doctor": "el diagnóstico", "alerts": "las alertas", "history": "el historial",
	"last_report": "el último reporte",
}

// Reply is what one Send produces for the UI.
type Reply struct {
	Text      string   // the model's answer
	ToolLines []string // "· consultando memoria…"
	Notes     []string // redaction notice, action results, cancellations
	Pending   *Plan    // an action waiting for the user's "si"
}

// Session is one conversation: history, toolbox and at most one pending plan.
// It is not safe for concurrent Send calls; the UIs send one message at a time.
type Session struct {
	p       Provider
	tb      *Toolbox
	history []Message
	pending *Plan
	pendTo  string // tool name of the pending plan
	home    string
	user    string
}

// NewSession starts an empty conversation.
func NewSession(p Provider, tb *Toolbox) *Session {
	s := &Session{p: p, tb: tb}
	s.home, _ = os.UserHomeDir()
	if u, err := user.Current(); err == nil {
		s.user = u.Username
	}
	return s
}

// Provider is the engine of the session.
func (s *Session) Provider() Provider { return s.p }

// Pending is the plan waiting for "si", or nil.
func (s *Session) Pending() *Plan { return s.pending }

// Reset forgets the conversation and any pending plan.
func (s *Session) Reset() {
	s.history, s.pending, s.pendTo = nil, nil, ""
}

// Send handles one user message. When a plan is pending, only an explicit
// affirmative (core.IsAffirmative) executes it; anything else cancels it. The
// outcome is told to the model together with the user's text.
func (s *Session) Send(ctx context.Context, text string) (Reply, error) {
	var r Reply
	content := text
	if s.pending != nil {
		plan, tool := s.pending, s.pendTo
		s.pending, s.pendTo = nil, ""
		var outcome string
		if core.IsAffirmative(text) {
			res, err := plan.Execute()
			if err != nil {
				outcome = "falló: " + err.Error()
				r.Notes = append(r.Notes, "✗ "+err.Error())
			} else {
				outcome = "ejecutada: " + res
				r.Notes = append(r.Notes, "✓ "+res)
			}
		} else {
			outcome = "cancelada por el usuario (no respondió «si»)"
			r.Notes = append(r.Notes, "cancelado: no se ejecutó nada")
		}
		if s.p.Remote {
			outcome = RedactResult(outcome)
		}
		content = fmt.Sprintf("%s\n\n[nota del sistema: la acción %s fue %s]", text, tool, outcome)
	}
	if s.p.Remote {
		red, n := RedactText(content, s.home, s.user)
		if n > 0 {
			content = red
			r.Notes = append(r.Notes, redactNote(n))
		}
	}

	start := len(s.history)
	s.history = append(s.history, Message{Role: "user", Content: content})
	if err := s.loop(ctx, &r); err != nil {
		s.history = s.history[:start] // keep the history valid for the next turn
		s.pending, s.pendTo = nil, ""
		r.Pending = nil
		return r, err
	}
	return r, nil
}

func redactNote(n int) string {
	if n == 1 {
		return "se ocultó 1 dato privado antes de enviar a Groq"
	}
	return fmt.Sprintf("se ocultaron %d datos privados antes de enviar a Groq", n)
}

// loop runs the model until it answers with text, proposes an action or uses
// up its tool budget.
func (s *Session) loop(ctx context.Context, r *Reply) error {
	used := 0
	for {
		tools := s.tb.Defs()
		if used >= maxToolsPerTurn {
			tools = nil
		}
		m, err := s.complete(ctx, tools)
		if err != nil {
			return err
		}
		m.Role = "assistant"
		if s.p.Remote {
			m.Content, _ = RedactText(m.Content, s.home, s.user)
		}
		s.history = append(s.history, m)
		if len(m.ToolCalls) == 0 {
			r.Text = strings.TrimSpace(m.Content)
			return nil
		}
		if tools == nil {
			// The budget is spent: answer the calls so the history stays valid.
			for _, c := range m.ToolCalls {
				s.toolReply(c, map[string]any{"error": "tope de herramientas alcanzado en este turno"})
			}
			r.Text = strings.TrimSpace(m.Content)
			if r.Text == "" {
				r.Text = "Consulté lo que pude en este turno. Pregúntame de nuevo para seguir."
			}
			return nil
		}
		for _, c := range m.ToolCalls {
			used += s.runCall(ctx, c, used, r)
		}
		if s.pending != nil {
			r.Pending = s.pending
			r.Text = strings.TrimSpace(m.Content)
			return nil
		}
	}
}

func (s *Session) complete(ctx context.Context, tools []ToolDef) (Message, error) {
	ctx, cancel := context.WithTimeout(ctx, AICallTimeout)
	defer cancel()
	msgs := append([]Message{{Role: "system", Content: systemPrompt}}, compactOldResults(trimHistory(s.history, historyKeep))...)
	return s.p.Client.Complete(ctx, msgs, tools)
}

// runCall answers one tool call and returns how many tool runs it used.
func (s *Session) runCall(ctx context.Context, c ToolCall, used int, r *Reply) int {
	tool, ok := s.tb.Lookup(c.Name)
	if !ok {
		s.toolReply(c, map[string]any{"error": "herramienta desconocida: " + c.Name})
		return 0
	}
	args := json.RawMessage(c.Args)
	if strings.TrimSpace(c.Args) != "" && !json.Valid(args) {
		s.toolReply(c, map[string]any{"error": "argumentos JSON inválidos"})
		return 0
	}
	if s.pending != nil {
		s.toolReply(c, map[string]any{"status": "rejected", "reason": "ya hay un plan pendiente"})
		return 0
	}
	if used >= maxToolsPerTurn {
		s.toolReply(c, map[string]any{"error": "tope de herramientas alcanzado en este turno"})
		return 0
	}
	if tool.Action {
		plan, err := tool.Plan(ctx, args)
		var np NoPlan
		switch {
		case errors.As(err, &np):
			s.toolReply(c, map[string]any{"status": "nothing_to_do", "message": np.Msg})
		case err != nil:
			s.toolReply(c, map[string]any{"error": err.Error()})
		default:
			s.pending, s.pendTo = plan, c.Name
			reply := map[string]any{"status": "pending_confirmation"}
			if !s.p.Remote {
				reply["plan"] = plan.Lines
			}
			s.toolReply(c, reply)
		}
		return 1
	}
	r.ToolLines = append(r.ToolLines, "· consultando "+labelOf(c.Name)+"…")
	out, err := tool.Run(ctx, args)
	if err != nil {
		s.toolReply(c, map[string]any{"error": err.Error()})
		return 1
	}
	s.history = append(s.history, Message{Role: "tool", ToolCallID: c.ID, Name: c.Name, Content: out})
	return 1
}

func labelOf(name string) string {
	if l, ok := toolLabels[name]; ok {
		return l
	}
	return name
}

// toolReply appends a JSON tool message (redacted for a remote engine).
func (s *Session) toolReply(c ToolCall, v any) {
	b, _ := json.Marshal(v)
	content := string(b)
	if s.p.Remote {
		content = RedactResult(content)
	}
	s.history = append(s.history, Message{Role: "tool", ToolCallID: c.ID, Name: c.Name, Content: content})
}

// compactOldResults replaces the tool results of previous turns with a short
// marker: their conclusions already live in the assistant's answers, and
// resending them wastes the engine's token budget. The tool messages stay so
// every tool call keeps its reply. The history itself is not modified.
func compactOldResults(h []Message) []Message {
	lastUser := -1
	for i, m := range h {
		if m.Role == "user" {
			lastUser = i
		}
	}
	out := make([]Message, len(h))
	copy(out, h)
	for i := 0; i < lastUser; i++ {
		if out[i].Role == "tool" {
			out[i].Content = `{"omitido":"resultado de un turno anterior; consulta de nuevo si lo necesitas"}`
		}
	}
	return out
}

// trimHistory keeps the last n messages, starting at a user message so an
// assistant tool call is never separated from its tool replies.
func trimHistory(h []Message, n int) []Message {
	if len(h) <= n {
		return h
	}
	h = h[len(h)-n:]
	for i, m := range h {
		if m.Role == "user" {
			return h[i:]
		}
	}
	return nil
}
