package chat

import (
	"strings"
	"testing"
)

func TestRedactText(t *testing.T) {
	got, n := RedactText("por qué /Users/someone/Projects/app pesa tanto, soy someone", "/Users/someone", "someone")
	if got != "por qué [ruta] pesa tanto, soy [usuario]" || n != 2 {
		t.Fatalf("got %q n=%d", got, n)
	}
	plain := "¿qué app usa más memoria? va a 3/4 de carga"
	if got, n := RedactText(plain, "/Users/someone", "someone"); got != plain || n != 0 {
		t.Fatalf("plain text changed: %q n=%d", got, n)
	}
	got, n = RedactText("borra ~/Library/Caches/x y la imagen "+strings.Repeat("ab", 32)+".", "/Users/someone", "someone")
	if got != "borra [ruta] y la imagen [hash]." || n != 2 {
		t.Fatalf("got %q n=%d", got, n)
	}
	if got, _ := RedactText("someoneelse y Someone", "/Users/someone", "someone"); got != "someoneelse y Someone" {
		t.Fatalf("user must match whole words only, got %q", got)
	}
}

func TestRedactResult(t *testing.T) {
	in := `{"top":"/Users/someone/x/y","id":"` + strings.Repeat("f", 40) + `","gb":12.5}`
	out := RedactResult(in)
	if strings.Contains(out, "/Users") || strings.Contains(out, "ffff") || !strings.Contains(out, "12.5") {
		t.Fatalf("got %s", out)
	}
}
