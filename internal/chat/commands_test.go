package chat

import (
	"strings"
	"testing"
)

func TestExpandCommand(t *testing.T) {
	if p, ok := ExpandCommand(" /memoria "); !ok || !strings.Contains(p, "memoria") {
		t.Fatalf("/memoria must expand: %q %v", p, ok)
	}
	if _, ok := ExpandCommand("/nada"); ok {
		t.Fatal("unknown commands are sent as text")
	}
	for _, c := range Commands {
		if !strings.Contains(HelpText(), c.Name) {
			t.Fatalf("help misses %s", c.Name)
		}
	}
}

func TestPlain(t *testing.T) {
	got := Plain("**Resumen**\n- **CPU:** 46 %\n| a | b |\n|---|---|")
	if strings.Contains(got, "**") || !strings.Contains(got, "• CPU: 46 %") || !strings.Contains(got, "a · b") || strings.Contains(got, "---") {
		t.Fatalf("not tidy: %q", got)
	}
}
