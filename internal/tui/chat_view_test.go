package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/chat"
	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"

	tea "github.com/charmbracelet/bubbletea"
)

type planAI struct{ n int }

func (p *planAI) Complete(context.Context, []chat.Message, []chat.ToolDef) (chat.Message, error) {
	p.n++
	if p.n == 1 {
		return chat.Message{Role: "assistant", ToolCalls: []chat.ToolCall{{ID: "c1", Name: "clean_safe", Args: "{}"}}}, nil
	}
	return chat.Message{Role: "assistant", Content: "Entendido."}, nil
}

type tuiCleaner struct{ calls int }

func (c *tuiCleaner) Clean([]core.CleanableItem) []core.DeleteResult { c.calls++; return nil }

func withChatSession(t *testing.T) *tuiCleaner {
	t.Helper()
	cc := &tuiCleaner{}
	d := chat.Deps{
		Analyze: func() []core.AnalysisResult {
			return []core.AnalysisResult{{Domain: "logs", Items: []core.CleanableItem{
				{Path: "/tmp/nada/l", Label: "l", SizeBytes: 1 << 20, Domain: "logs", Risk: core.RiskSafe, SafeToDelete: true},
			}}}
		},
		Now: time.Now, History: watch.Store{Dir: t.TempDir()},
		Cleaner: func() chat.Cleaner { return cc }, AuditDir: t.TempDir(),
	}
	orig := chatSessionFn
	chatSessionFn = func() (*chat.Session, error) {
		p := chat.Provider{Name: "ollama", Model: "qwen2.5", Client: &planAI{}}
		return chat.NewSession(p, chat.NewToolbox(d, false, true)), nil
	}
	t.Cleanup(func() { chatSessionFn = orig })
	return cc
}

// openChat presses i and delivers the session-ready message.
func openChat(t *testing.T, m model) model {
	t.Helper()
	nm, cmd := m.onKey(keyRunes('i'))
	m = nm.(model)
	if m.mode != chatMode {
		t.Fatalf("i must open the chat, mode=%v", m.mode)
	}
	return deliver(t, m, cmd)
}

// deliver runs a command and feeds its chat messages back into the model.
func deliver(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	for _, msg := range drainCmd(cmd) {
		switch msg.(type) {
		case chatReadyMsg, chatReplyMsg:
			nm, _ := m.Update(msg)
			m = nm.(model)
		}
	}
	return m
}

func typeText(m model, s string) model {
	for _, r := range s {
		k := keyRunes(r)
		if r == ' ' {
			k = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		}
		nm, _ := m.onKey(k)
		m = nm.(model)
	}
	return m
}

func TestChatModeCapturesShortcuts(t *testing.T) {
	withChatSession(t)
	eng := &watch.Engine{Eval: watch.NewEvaluator(), Notifier: &watch.Notifier{}}
	orig := watchEngine
	watchEngine = eng
	t.Cleanup(func() { watchEngine = orig })

	m := openChat(t, sizedAt(80, 24))
	view := m.openView
	m = typeText(m, "mucha memoria w q a")
	if m.chatInput != "mucha memoria w q a" || m.mode != chatMode || m.openView != view || eng.Status().Paused {
		t.Fatalf("typing must only fill the input: %q mode=%v paused=%v", m.chatInput, m.mode, eng.Status().Paused)
	}
}

func TestChatEscReturnsKeepingLog(t *testing.T) {
	withChatSession(t)
	m := openChat(t, sizedAt(80, 24))
	m.chatLog = []string{"tú> hola"}
	nm, _ := m.onKey(tea.KeyMsg{Type: tea.KeyEsc})
	m = nm.(model)
	if m.mode != normalMode || len(m.chatLog) != 1 || m.chat == nil {
		t.Fatal("Esc must return to the menu and keep the conversation")
	}
	nm, _ = m.onKey(keyRunes('i'))
	if nm.(model).mode != chatMode || len(nm.(model).chatLog) != 1 {
		t.Fatal("reopening keeps the log")
	}
}

func TestChatGateInTUI(t *testing.T) {
	cc := withChatSession(t)
	m := openChat(t, sizedAt(80, 24))
	m = typeText(m, "limpia")
	nm, cmd := m.onKey(tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, nm.(model), cmd)
	if m.chat.Pending() == nil || !strings.Contains(m.View(), "Escribe «si»") {
		t.Fatalf("the plan and the gate must be shown:\n%s", m.View())
	}
	m = typeText(m, "no")
	nm, cmd = m.onKey(tea.KeyMsg{Type: tea.KeyEnter})
	m = deliver(t, nm.(model), cmd)
	if cc.calls != 0 || m.chat.Pending() != nil || !strings.Contains(strings.Join(m.chatLog, "\n"), "cancelado") {
		t.Fatalf("no must cancel: cleaner=%d log=%v", cc.calls, m.chatLog)
	}
}

func TestChatFitsWidths(t *testing.T) {
	plan := &chat.Plan{Tool: "clean_safe", Risk: "warn", Lines: []string{"Borrar 12 elementos · 30.7 GB · solo safe", "Dominios: browser, dev_caches, logs, repos"}}
	log := []string{"tú> ¿por qué va lento el equipo esta mañana?", "· consultando memoria…",
		"IA> " + strings.Repeat("La memoria está casi llena y el swap trabaja mucho. ", 4)}
	for _, w := range []int{40, 50, 60, 80} {
		out := renderChat(log, plan, "si", false, "ollama · qwen2.5", "", w, 18)
		assertLinesFit(t, "chat", out, w)
		assertNoStructLeak(t, "chat", out)
		if !strings.Contains(out, "si") || !strings.Contains(out, "Plan") {
			t.Fatalf("width %d: missing parts:\n%s", w, out)
		}
	}
	withChatSession(t)
	m := openChat(t, sizedAt(80, 24))
	m.chatLog = log
	view := m.View()
	assertLinesFit(t, "frame", view, 80)
	if h := strings.Count(view, "\n") + 1; h > 24 {
		t.Fatalf("frame taller than 24: %d", h)
	}
}

func TestChatWithoutProvider(t *testing.T) {
	orig := chatSessionFn
	chatSessionFn = func() (*chat.Session, error) { return nil, chat.ErrNoProvider }
	t.Cleanup(func() { chatSessionFn = orig })
	m := openChat(t, sizedAt(80, 24))
	if !strings.Contains(m.View(), "ollama serve") {
		t.Fatalf("the panel must explain how to enable an engine:\n%s", m.View())
	}
	m = typeText(m, "hola")
	nm, cmd := m.onKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || nm.(model).chatBusy {
		t.Fatal("without an engine nothing is sent")
	}
}

func TestRenderIAIsTidy(t *testing.T) {
	text := "**Resumen de tu Mac**\n\n- **Modelo:** MacBook Pro (MacBookPro18,3)\n- **CPU:** 8 núcleos (6 performance + 2 efficiency) — uso actual 46 %\n1. Cierra Chrome\n| a | b |\n|---|---|\nSi necesitas más, avísame."
	for _, w := range []int{30, 50, 80} {
		out := strings.Join(renderIA(text, w), "\n")
		assertLinesFit(t, "ia", out, w)
		if strings.Contains(out, "**") || strings.Contains(out, "|---") {
			t.Fatalf("w=%d markdown markers must not show:\n%s", w, out)
		}
		if !strings.Contains(out, "• ") || !strings.HasPrefix(out, "IA> ") || !strings.Contains(out, "a · b") {
			t.Fatalf("w=%d bullets, label or table row missing:\n%s", w, out)
		}
	}
}
