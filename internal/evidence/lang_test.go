package evidence

import "testing"

func TestLangFromEnv(t *testing.T) {
	for in, want := range map[string]string{"es_CO.UTF-8": "es", "es": "es", "en_US.UTF-8": "en", "": "en", "C": "en", "POSIX": "en", "fr_FR.UTF-8": "en"} {
		if got := LangFromEnv(in); got != want {
			t.Errorf("LangFromEnv(%q) = %q, want %q", in, got, want)
		}
	}
}
