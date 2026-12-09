package evidence

import "fmt"

// Text returns the string for key in lang; any language other than "es" is
// English. A missing key shows as ??key?? so tests catch it.
func Text(lang, key string) string {
	table := en
	if lang == "es" {
		table = es
	}
	if s, ok := table[key]; ok {
		return s
	}
	return "??" + key + "??"
}

// Textf is Text with fmt arguments.
func Textf(lang, key string, args ...any) string { return fmt.Sprintf(Text(lang, key), args...) }

var es = map[string]string{
	"title": "Evidencia del equipo", "period": "Periodo", "generated": "Generado", "host": "Equipo",
	"model": "Modelo", "chip": "Chip", "ram": "Memoria", "os": "macOS", "serial": "Número de serie",
	"verdict_title":     "Veredicto",
	"verdict_memory":    "Los datos son compatibles con memoria insuficiente",
	"verdict_cpu":       "Los datos son compatibles con una CPU saturada",
	"verdict_disk":      "Los datos muestran poco espacio libre en disco",
	"verdict_thermal":   "Los datos muestran problemas térmicos",
	"verdict_attention": "Hay puntos de atención, pero no un problema concluyente",
	"verdict_ok":        "Sin problemas en el periodo medido",
	"verdict_no_data":   "Datos insuficientes para concluir",

	"finding_memory_pressure": "Presión de memoria en aviso o crítica",
	"finding_swap_avg":        "Swap usado (promedio)",
	"finding_paging":          "Paginación intensa (swap-out > 20 MB/s)",
	"finding_cpu_busy":        "CPU saturada (carga > 2 por núcleo y libre < 20 %)",
	"finding_disk_low":        "Disco con poco espacio (< 10 GB o < 5 %)",
	"finding_thermal":         "Estado térmico en alerta",
	"col_rule":                "Regla", "col_value": "Medido", "col_attention": "Atención", "col_problem": "Problema", "col_result": "Resultado",
	"level_ok": "En orden", "level_attention": "Atención", "level_problem": "Problema",
	"any": "cualquiera",

	"coverage_title": "Cobertura de los datos",
	"coverage_line":  "%d muestras en %d días con datos · %s horas medidas",
	"days_without":   "Días sin datos",
	"none":           "ninguno",
	"chart_mem":      "Memoria y swap usados (%)",
	"chart_load":     "Carga por núcleo (la línea marca 2)",
	"chart_cov":      "Muestras por día",
	"legend_mem":     "Memoria", "legend_swap": "Swap",
	"top_cpu": "Apps que más CPU usan", "top_mem": "Apps que más memoria usan", "samples": "muestras",

	"no_data_title": "Aún no hay datos suficientes para concluir",
	"no_data_hint":  "Deja la escucha corriendo (mac-toolkit watch, o la TUI abierta) durante al menos dos días distintos y vuelve a generar este informe.",
	"no_data_need":  "Se necesitan al menos %d días con datos y %d muestras.",

	"how_title":  "Cómo se calculó",
	"how_body":   "Cada regla se evalúa sobre el porcentaje de muestras medidas (una cada 15 s) en el periodo; el swap usa el promedio. Los umbrales son los de las alertas de la escucha. El veredicto describe lo medido y no sustituye una revisión técnica.",
	"share_note": "Versión para compartir: sin número de serie ni nombres de apps.",
	"footer":     "Generado por mac-toolkit %s",
}

var en = map[string]string{
	"title": "Equipment evidence", "period": "Period", "generated": "Generated", "host": "Equipment",
	"model": "Model", "chip": "Chip", "ram": "Memory", "os": "macOS", "serial": "Serial number",
	"verdict_title":     "Verdict",
	"verdict_memory":    "The data is consistent with insufficient memory",
	"verdict_cpu":       "The data is consistent with a saturated CPU",
	"verdict_disk":      "The data shows low free disk space",
	"verdict_thermal":   "The data shows thermal problems",
	"verdict_attention": "There are points of attention, but no conclusive problem",
	"verdict_ok":        "No problems in the measured period",
	"verdict_no_data":   "Not enough data to conclude",

	"finding_memory_pressure": "Memory pressure at warning or critical",
	"finding_swap_avg":        "Swap used (average)",
	"finding_paging":          "Heavy paging (swap-out > 20 MB/s)",
	"finding_cpu_busy":        "CPU saturated (load > 2 per core and idle < 20 %)",
	"finding_disk_low":        "Low disk space (< 10 GB or < 5 %)",
	"finding_thermal":         "Thermal state in alert",
	"col_rule":                "Rule", "col_value": "Measured", "col_attention": "Attention", "col_problem": "Problem", "col_result": "Result",
	"level_ok": "OK", "level_attention": "Attention", "level_problem": "Problem",
	"any": "any",

	"coverage_title": "Data coverage",
	"coverage_line":  "%d samples over %d days with data · %s hours measured",
	"days_without":   "Days without data",
	"none":           "none",
	"chart_mem":      "Memory and swap used (%)",
	"chart_load":     "Load per core (the line marks 2)",
	"chart_cov":      "Samples per day",
	"legend_mem":     "Memory", "legend_swap": "Swap",
	"top_cpu": "Apps using the most CPU", "top_mem": "Apps using the most memory", "samples": "samples",

	"no_data_title": "Not enough data to conclude yet",
	"no_data_hint":  "Leave the listening mode running (mac-toolkit watch, or the TUI open) for at least two different days and generate this report again.",
	"no_data_need":  "At least %d days with data and %d samples are needed.",

	"how_title":  "How it was calculated",
	"how_body":   "Each rule is evaluated over the percentage of measured samples (one every 15 s) in the period; swap uses the average. Thresholds are those of the listening-mode alerts. The verdict describes what was measured and does not replace a technical review.",
	"share_note": "Shareable version: no serial number or app names.",
	"footer":     "Generated by mac-toolkit %s",
}
