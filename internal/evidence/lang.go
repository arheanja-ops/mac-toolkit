package evidence

import "strings"

// LangFromEnv maps $LANG to a report language: es_* → es, anything else → en.
func LangFromEnv(lang string) string {
	if strings.HasPrefix(strings.ToLower(lang), "es") {
		return "es"
	}
	return "en"
}
