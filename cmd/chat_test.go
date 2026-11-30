package cmd

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/arheanja-ops/mac-toolkit/internal/chat"
	"github.com/arheanja-ops/mac-toolkit/internal/core"
	"github.com/arheanja-ops/mac-toolkit/internal/watch"
)

// scriptAI asks for clean_safe on the first call and answers text after.
type scriptAI struct{ n int }

func (s *scriptAI) Complete(context.Context, []chat.Message, []chat.ToolDef) (chat.Message, error) {
	s.n++
	if s.n == 1 {
		return chat.Message{Role: "assistant", ToolCalls: []chat.ToolCall{{ID: "c1", Name: "clean_safe", Args: "{}"}}}, nil
	}
	return chat.Message{Role: "assistant", Content: "De acuerdo."}, nil
}

type countCleaner struct{ calls int }

func (c *countCleaner) Clean(items []core.CleanableItem) []core.DeleteResult {
	c.calls++
	return nil
}

func testChatSession(t *testing.T) (*chat.Session, *countCleaner) {
	t.Helper()
	cc := &countCleaner{}
	d := chat.Deps{
		Analyze: func() []core.AnalysisResult {
			return []core.AnalysisResult{{Domain: "dev_caches", Items: []core.CleanableItem{
				{Path: "/tmp/nada/x", Label: "x", SizeBytes: 1 << 20, Domain: "dev_caches", Risk: core.RiskSafe, SafeToDelete: true},
			}}}
		},
		Now:      time.Now,
		History:  watch.Store{Dir: t.TempDir()},
		Cleaner:  func() chat.Cleaner { return cc },
		AuditDir: t.TempDir(),
	}
	p := chat.Provider{Name: "ollama", Model: "qwen2.5", Client: &scriptAI{}}
	return chat.NewSession(p, chat.NewToolbox(d, false, false)), cc
}

func TestREPLGateAndExit(t *testing.T) {
	s, cc := testChatSession(t)
	var out bytes.Buffer
	if err := runChatREPL(strings.NewReader("limpia\nno\n/salir\n"), &out, s); err != nil {
		t.Fatal(err)
	}
	if cc.calls != 0 || !strings.Contains(out.String(), "Escribe «si»") || !strings.Contains(out.String(), "cancelado") {
		t.Fatalf("cleaner=%d out:\n%s", cc.calls, out.String())
	}

	s, cc = testChatSession(t)
	out.Reset()
	if err := runChatREPL(strings.NewReader("limpia\n"), &out, s); err != nil {
		t.Fatal(err)
	}
	if cc.calls != 0 || !strings.Contains(out.String(), "sin ejecutar") {
		t.Fatalf("EOF with a pending plan must cancel it: cleaner=%d out:\n%s", cc.calls, out.String())
	}
}

func TestREPLSiExecutesAndLocalCommands(t *testing.T) {
	s, cc := testChatSession(t)
	var out bytes.Buffer
	if err := runChatREPL(strings.NewReader("limpia\nsi\n/motor\n/limpiar\n"), &out, s); err != nil {
		t.Fatal(err)
	}
	if cc.calls != 1 {
		t.Fatalf("si must execute once, got %d", cc.calls)
	}
	if !strings.Contains(out.String(), "ollama · qwen2.5") || !strings.Contains(out.String(), "Conversación borrada") {
		t.Fatalf("out:\n%s", out.String())
	}
}
