package chat

import (
	"regexp"
	"strings"
)

// Command is a slash shortcut: typing it sends a ready-made request to the
// assistant, which answers with its tools. Actions still go through the
// human «si».
type Command struct {
	Name, Help, Prompt string
}

// Commands lists the shortcuts, in the order /ayuda shows them.
var Commands = []Command{
	{"/resumen", "resumen completo del equipo", "Dame un resumen completo de mi Mac: sistema, memoria, CPU, disco y alertas activas."},
	{"/memoria", "estado de la memoria y el swap", "Revisa la memoria y el swap y resume su estado."},
	{"/cpu", "uso de CPU y carga", "Revisa la CPU y la carga y resume su estado."},
	{"/disco", "análisis de disco y espacio recuperable", "Analiza el disco y dime cuánto se puede recuperar de forma segura."},
	{"/procesos", "procesos que más consumen", "Muestra los procesos y apps que más CPU y memoria consumen."},
	{"/bateria", "estado de la batería", "Revisa la batería y resume su estado."},
	{"/red", "estado de la red", "Revisa la red y resume su estado."},
	{"/sistema", "datos del sistema", "Resume los datos del sistema: modelo, chip, macOS y tiempo encendido."},
	{"/doctor", "diagnóstico con recomendaciones", "Haz el diagnóstico del equipo (doctor) y dime qué recomiendas."},
	{"/alertas", "alertas activas", "Dime qué alertas hay activas ahora y cuáles hubo recientemente."},
	{"/historial", "alertas de las últimas 24 horas", "Resume el historial de alertas de las últimas 24 horas."},
	{"/reporte", "generar y guardar un reporte completo", "Genera y guarda un reporte completo del equipo."},
	{"/ultimo", "último reporte guardado", "Resume el último reporte guardado."},
	{"/abrir", "abrir el último reporte", "Abre el último reporte guardado."},
	{"/exportar", "exportar el reporte a Descargas", "Exporta el último reporte a la carpeta Descargas."},
	{"/liberar", "proponer limpieza segura", "Propón liberar espacio limpiando solo lo que es seguro."},
}

// ExpandCommand turns a slash shortcut into the request sent to the model.
func ExpandCommand(line string) (string, bool) {
	line = strings.TrimSpace(line)
	for _, c := range Commands {
		if line == c.Name {
			return c.Prompt, true
		}
	}
	return "", false
}

// HelpText lists every shortcut, including the local ones.
func HelpText() string {
	var b strings.Builder
	b.WriteString("Atajos (o escribe tu pregunta con tus palabras):\n")
	for _, c := range Commands {
		b.WriteString("  " + c.Name + strings.Repeat(" ", max(11-len(c.Name), 1)) + c.Help + "\n")
	}
	b.WriteString("  /motor     muestra qué IA responde\n  /limpiar   borra la conversación\n  /salir     termina")
	return b.String()
}

var mdMark = regexp.MustCompile("(\\*\\*|`)")

// Plain turns the model's light markdown into terminal text: no ** or ticks,
// bullets as •, tables as rows.
func Plain(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case t == "|" || (strings.HasPrefix(t, "|") && strings.Trim(t, "|-: ") == ""):
			continue
		case strings.Count(t, "|") >= 2:
			cells := strings.Split(strings.Trim(t, "|"), "|")
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			l = strings.Join(cells, " · ")
		case strings.HasPrefix(t, "# "), strings.HasPrefix(t, "## "), strings.HasPrefix(t, "### "):
			l = strings.TrimLeft(t, "# ")
		case strings.HasPrefix(t, "- "), strings.HasPrefix(t, "* "):
			l = "  • " + t[2:]
		}
		out = append(out, mdMark.ReplaceAllString(l, ""))
	}
	return strings.Join(out, "\n")
}
