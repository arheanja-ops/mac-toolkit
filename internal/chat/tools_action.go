package chat

import (
	"context"
	"encoding/json"
	"errors"
)

var errNotYet = errors.New("acción no disponible todavía")

// registerActions declares the human-gated actions. Their plans are built in
// the action step; until then they refuse.
func (t *Toolbox) registerActions() {
	stub := func(context.Context, json.RawMessage) (*Plan, error) { return nil, errNotYet }
	act := func(name, desc string, props map[string]any, tuiOnly bool) {
		t.add(Tool{Def: ToolDef{Name: name, Description: desc, Params: schema(props)}, Action: true, TUIOnly: tuiOnly, Plan: stub})
	}
	act("clean_safe", "Propone borrar solo los elementos safe (todos o los de un dominio). No se ejecuta sin la confirmación del usuario.",
		map[string]any{"domain": stringProp("dominio opcional, p. ej. dev_caches")}, false)
	act("save_report", "Propone guardar un reporte (md, json, html y variante share).", nil, false)
	act("open_report", "Propone abrir en el navegador el html del último reporte.",
		map[string]any{"share": boolProp("abrir la variante share")}, false)
	act("export_report", "Propone copiar el último reporte a una carpeta (por defecto ~/Downloads).",
		map[string]any{"dest": stringProp("carpeta de destino"), "share": boolProp("exportar solo la variante share")}, false)
	act("watch_pause", "Propone pausar el modo escucha.", nil, true)
	act("watch_resume", "Propone reanudar el modo escucha.", nil, true)
	act("notifications", "Propone activar o desactivar las notificaciones de la escucha.",
		map[string]any{"on": boolProp("true para activarlas, false para desactivarlas")}, true)
}
