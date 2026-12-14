# 🖥 Mac Toolkit — Go CLI

[![CI](https://github.com/arheanja-ops/mac-toolkit/actions/workflows/ci.yml/badge.svg)](https://github.com/arheanja-ops/mac-toolkit/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/arheanja-ops/mac-toolkit.svg)](https://pkg.go.dev/github.com/arheanja-ops/mac-toolkit)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

CLI nativo para macOS: limpieza de disco, monitoreo del sistema, y optimización.
Incluye una **TUI interactiva estilo k9s** (dos paneles + header en vivo), un **modo
escucha** con alertas y un **chat con IA** que consulta tu Mac y propone acciones que
solo se ejecutan con tu «si». Binario único, cero dependencias de runtime.

<p align="center">
  <img src="docs/assets/flow-analyze-report-clean.svg" alt="Analizar, reportar, exportar y limpiar con confirmación" width="100%">
</p>

| | |
|---|---|
| 🧹 **Disco** | 11 dominios en paralelo, preview con riesgo, limpieza solo de items `safe` con `si`, blacklist y audit |
| 📄 **Reportes** | md, json y html autocontenido + variante share sin rutas; `--out`/`e` los exporta a la carpeta que elijas |
| 📈 **Escucha** | muestra cada 15 s (≈0,6 % de CPU), alertas sostenidas, notificaciones e historial de 7 días |
| 💬 **Chat con IA** | Ollama local o Groq; lee datos en vivo y propone acciones con plan calculado por el código |
| 🩺 **Doctor** | diagnóstico priorizado (heurístico o Groq), siempre solo lectura |
| 🔌 **MCP** | 12 tools para usar el toolkit desde clientes de chat |

## Instalación

### Recomendado: `go install`

```bash
go install github.com/arheanja-ops/mac-toolkit@latest      # o @vX.Y.Z para fijar versión
```

Instala en `$(go env GOPATH)/bin`. Con este método `--version` muestra la versión pero
commit y fecha quedan como `none`/`unknown`.

### Alternativa: binario del release (con commit y fecha)

Descarga el binario del release y verifica su checksum cuando quieras commit y fecha reales.

```bash
VERSION=v1.9.0                 # versión a instalar (ver Releases)
ARCH=arm64                     # arm64 (Apple Silicon) o amd64 (Intel)
TMP=$(mktemp -d)

gh release download "$VERSION" --repo arheanja-ops/mac-toolkit \
  -p "*darwin_${ARCH}.tar.gz" -p checksums.txt -D "$TMP"

# Verificar el checksum antes de instalar (debe imprimir "OK")
(cd "$TMP" && grep "darwin_${ARCH}" checksums.txt | shasum -a 256 -c -)

tar -xzf "$TMP"/mac-toolkit_*_darwin_${ARCH}.tar.gz -C "$TMP"
DEST="$(go env GOPATH)/bin/mac-toolkit"            # o cualquier directorio de tu PATH
[ -f "$DEST" ] && cp -p "$DEST" "$DEST.prev"       # respaldo del binario actual
install -m 755 "$TMP/mac-toolkit" "$DEST"

mac-toolkit --version          # versión, commit y fecha reales
```

Requiere la GitHub CLI (`gh`).

### Alternativa: desde el código fuente

```bash
git clone https://github.com/arheanja-ops/mac-toolkit.git
cd mac-toolkit
go build -o bin/toolkit .
./bin/toolkit --help

# O instalar globalmente (escribe /usr/local/bin/toolkit):
make install
```

> Requisitos: macOS (Apple Silicon o Intel); Go 1.25+ solo para compilar desde el código.

### Versión (`--version`)

```bash
mac-toolkit --version
```

La versión se resuelve así (`cmd/root.go`, `resolveBuildInfo`):

- **Binario del release (GoReleaser):** versión, commit y fecha inyectados por
  `-ldflags`.
- **`go install ...@vX.Y.Z`**: no hay ldflags, así que la versión se lee de
  `runtime/debug.ReadBuildInfo()`. Verificado con `@v1.7.1`:
  `mac-toolkit version v1.7.1 (commit none, built unknown)`.
- **Build local en un checkout (`go build`):** el toolchain puede derivar la
  versión del VCS (p. ej. `v1.7.1+dirty`) y completar commit y fecha.

Commit y fecha de compilación reales (inyectados) solo vienen en los binarios del
release; con `go install` aparecen como `none`/`unknown`.

## Uso

### TUI interactiva (estilo k9s) — recomendado

```bash
mac-toolkit          # sin argumentos abre la TUI de dos paneles
mac-toolkit tui      # equivalente explícito
```

Al abrir entra a una pantalla de bienvenida con un resumen del sistema. El layout:

- **Header en vivo** (se refresca solo): uso de disco, memoria, CPU y estado térmico.
- **Panel izquierdo** — menú por categorías; el cursor salta las cabeceras y la
  categoría activa siempre queda visible, incluso en 80x24.
- **Panel derecho** — resultado de la acción seleccionada, con scroll.

Menú (`internal/tui/actions.go`):

| Categoría | Entradas |
|-----------|----------|
| HEALTH | Doctor |
| DISK | Analyze · Status |
| CLEAN | Preview · Select & clean |
| MEMORY | Overview · Swap & paging · Top apps |
| CPU | Overview · Load · Top apps · Thermal |
| PROCESSES | Top by CPU · Top by memory · By app · Summary |
| SYSTEM | Battery · System info · Network |
| REPORTS | Last report · Saved reports · Save report · Open report · Export report · Evidence |
| ALERTS | Active alerts · History |
| CHAT | Assistant (chat con IA) |
| SESSION | Quit / Salir |

**Teclas en modo normal** (`internal/tui/model.go`):

| Tecla | Acción |
|-------|--------|
| `↑` `↓` | Mover (en el panel con foco) |
| `Tab` | Cambiar de panel |
| `⏎` | Ejecutar la acción seleccionada |
| `/` | Filtrar acciones (`Esc`/`⏎` cierran el filtro) |
| `a` | Analyze |
| `p` | Preview de limpieza (dry-run) |
| `c` | Abrir el modo selección de limpieza |
| `d` | Doctor (diagnóstico priorizado, solo lectura) |
| `m` | Memory (RAM, presión, swap, top apps; solo lectura) |
| `u` | CPU (user/sys/idle, load por núcleo, top apps) |
| `o` | Open report: abre el html del último reporte en el navegador |
| `e` | Export report: copia el último reporte a una carpeta (por defecto `~/Downloads`; `Tab` completo/share). Dentro de Evidence exporta el informe de evidencia |
| `i` | Chat con IA (CHAT → Assistant); `Esc` vuelve al menú sin perder la conversación |
| `n` | Notificaciones del modo escucha on/off |
| `w` | Pausar/reanudar el modo escucha |
| `r` | Refrescar la vista abierta (cualquiera del menú); sin vista abierta no hace nada |
| `q` · `Ctrl+C` · `Esc` | Salir (con filtro activo, `Esc` solo cierra el filtro) |

**Teclas en el modo selección de limpieza:** `↑↓` (o `k`/`j`) mover · `espacio`
marcar/desmarcar · `a` marcar todos los seguros · `n` ninguno · `⏎` continuar ·
`Esc` cancelar.

**Modal de confirmación:** escribir `si` + `⏎` borra; `Esc` o cualquier otra
entrada cancela sin borrar.

El panel **Doctor** muestra tres grupos (PERFORMANCE, QUICK WINS, REQUIERE
REVISIÓN), el contexto de disco y el motor usado (Groq o heurístico). Cada `d`/`r`
re-analiza sin caché. Es solo lectura y se adapta hasta 80x24.

Las vistas de **Memory** (`m`), **CPU** (`u`) y **Processes** son de solo lectura, se
refrescan solo a mano (`r`) y corren con spinner. Memory y CPU agrupan por aplicación.
Processes muestra tablas (PID, %CPU, %MEM, RSS y nombre; nunca rutas) que se adaptan al
ancho, un resumen por estado y la presión de memoria. El Doctor suma insights (CPU
saturada, tiempo de kernel elevado, paginación intensa, carga alta con CPU libre) a
partir de números agregados.

**Reportes.** Viven en una carpeta fija, independiente del directorio de trabajo:
`~/Library/Application Support/mac-toolkit/reports` (`os.UserConfigDir()/mac-toolkit/reports`).
`analyze --save` y **Save report** (REPORTS) escriben ahí `analysis_<fecha_hora>/` con el
reporte en tres formatos (`report.md`, `report.json`, `report.html`) más la variante
**share** en `share/` (sin rutas, nombres de archivo, etiquetas ni nombres de apps, para
compartir) e imprimen las rutas. Los tres formatos salen del mismo modelo, así que las
cifras coinciden. El **total recuperable** es seguro + a revisar y nunca incluye el uso del
volumen (`disk`), que se muestra aparte como contexto. El html es autocontenido (CSS en
línea, sin scripts ni recursos remotos) e imprimible.

`mac-toolkit report` y **Last report** muestran el último reporte formateado (tablas por
ancho); **Saved reports** lista fecha, tamaño, formatos y variantes; **Open report** (`o`)
y `report --open` abren el html con `open`. El audit de `clean` también se guarda en esa
carpeta (`cleanup_<fecha_hora>/audit.json`). Sin reportes, la TUI explica cómo crear el
primero. **Save report** escribe solo dentro de esa carpeta. **Export report** (`e`),
`report --out` y `analyze --out` copian el reporte a una carpeta que eliges (p. ej.
`~/Downloads`), siempre en una subcarpeta nueva `mac-toolkit-<reporte>` y sin sobrescribir
nada; con `--share` (o `Tab` en la TUI) se exporta solo la variante share.

#### ¿Qué es "memoria usada"?

`memoria usada = App Memory + Wired + Compressed`, la misma definición de Monitor de
Actividad, donde `App Memory = Anonymous pages − Pages purgeable` (de `vm_stat`, con el
tamaño de página real) y el total es `hw.memsize`. La caché de archivos no cuenta como
usada porque el sistema la devuelve cuando hace falta. Esa cifra es la que muestran
`system`, el header de la TUI, Memory y Doctor.

**Limpieza interactiva (TUI-2).** Además de analizar, la TUI puede **borrar**:

- `Preview` muestra el plan de limpieza (dry-run, nunca borra).
- `Clean (select & delete)` abre un modo selección con checkboxes. **Solo los
  items `safe` son marcables**; `warn`/`danger` se muestran atenuados con su
  razón y no se pueden marcar. Teclas: `espacio` marca · `a` todos los seguros ·
  `n` ninguno · `⏎` continuar · `Esc` cancelar.
- Al continuar aparece un **modal de confirmación**: debes escribir `si` y pulsar
  `⏎` para borrar (`core.IsAffirmative` también acepta `sí`/`yes`/`y`, igual que el
  CLI). Cualquier otra cosa cancela. El borrado pasa por la misma blacklist y
  escribe el mismo audit log que el CLI.

> Garantía: la TUI solo borra items `safe`, tras selección explícita y
> confirmación `si`. Detalles en [`docs/SAFETY.md`](docs/SAFETY.md).

```bash
mac-toolkit menu     # menú lineal (promptui) — fallback si no hay TUI
```

<p align="center">
  <img src="docs/assets/watch-mode.svg" alt="Modo escucha: muestras, reglas sostenidas, alertas, notificaciones e historial" width="100%">
</p>

**Modo escucha.** Mientras la TUI está abierta (o con `mac-toolkit watch`), el toolkit
toma una muestra liviana cada 15 s con `sysctl`, `vm_stat`, `iostat` y `statfs`. Además
lee `ps` cada 30 s y `pmset` cada 60 s; nunca usa `top`. Medido: ≈0,6 % de CPU y ~20 MB
de RAM. Alerta solo cuando un problema se sostiene:

| Alerta | Condición | Ventana |
|--------|-----------|---------|
| Presión de memoria | Warning / Critical | 2 min |
| Swap casi lleno | swap usado > 90 % | 2 min |
| Paginación intensa | swap-out > 20 MB/s | 2 min |
| CPU saturada | carga por núcleo > 2 y CPU libre < 20 % | 3 min |
| Carga con CPU libre | carga por núcleo > 2 y CPU libre > 50 % | 3 min |
| Disco casi lleno | libre < 10 GB o < 5 % | inmediata |
| Térmico | Throttled / Warning | 1 min |

Las alertas llegan como notificaciones de macOS, con anti-spam:
- 15 min de cooldown por regla, salvo que la alerta escale.
- Como máximo 6 por hora.
- El aviso de "resuelto" solo sale para las críticas.

`n` las activa o desactiva y `w` pausa o reanuda la escucha; `--no-notify` arranca con
las notificaciones apagadas. El header muestra `● escuchando` y `⚠ N` con las alertas
activas.

La categoría **ALERTS** tiene *Active alerts* (regla, severidad, desde cuándo, cifra) e
*History* (últimas 24 h por hora). El historial se guarda en
`~/Library/Application Support/mac-toolkit/history/AAAA-MM-DD.jsonl`, una línea por
muestra (números y nombre de la app top, sin rutas ni PIDs), con 7 días de retención.
`mac-toolkit history --since HH:MM` resume un rango. Es solo lectura: nunca mata
procesos ni cambia nada.

### Diagnóstico con IA — `doctor`

```bash
mac-toolkit doctor            # plan priorizado (performance / quick wins / revisión)
mac-toolkit doctor --no-ai    # fuerza el motor heurístico (sin IA)
mac-toolkit doctor --json     # salida estructurada para scripting
```

`doctor` es **solo lectura**: orquesta análisis + monitores y produce un plan
priorizado, nunca borra ni ejecuta acciones. Usa Groq si hay `GROQ_API_KEY`; si
no, o si la llamada falla o excede 20 s, cae en silencio a un motor heurístico
determinista (sin depender de internet). También está disponible en la TUI
(`d`) y como tool MCP `mac_doctor`. Configuración por entorno:

| Variable | Default | Propósito |
|----------|---------|-----------|
| `GROQ_API_KEY` | — (vacío → heurístico) | Autenticación Groq |
| `GROQ_MODEL` | `openai/gpt-oss-20b` | Modelo de inferencia |
| `GROQ_BASE_URL` | `https://api.groq.com/openai/v1` | Endpoint OpenAI-compatible |

> Privacidad: al usar IA solo se envían **agregados** (tamaños por dominio,
> métricas de sistema) — nunca rutas, nombres de archivo ni PIDs.

### Chat con IA — `chat` y tecla `i`

<p align="center">
  <img src="docs/assets/chat-gate.svg" alt="Chat con IA: herramientas de lectura, plan calculado por el código y confirmación humana" width="100%">
</p>

```bash
mac-toolkit chat                     # REPL en la terminal (/ayuda, /motor, /limpiar, /salir o Ctrl+D)
mac-toolkit chat --provider ollama   # fuerza el motor: auto | ollama | groq
```

**Atajos** (también en la TUI): `/resumen`, `/memoria`, `/cpu`, `/disco`, `/procesos`, `/bateria`,
`/red`, `/sistema`, `/doctor`, `/alertas`, `/historial`, `/ultimo`, y los que actúan con
plan y «si»: `/reporte` (generar y guardar), `/abrir`, `/exportar` y `/liberar`. `/ayuda` los lista.
Las respuestas salen ordenadas: frase de conclusión, viñetas y cifras en negrita.

En la TUI, `i` (o CHAT → Assistant) abre el panel: mientras escribes, los atajos no se
disparan; `Esc` vuelve al menú y la conversación se conserva.

Pregunta en español: *¿por qué va lento?*, *¿qué pasó a las 10?*, *¿qué puedo limpiar?*,
*¿cómo está la batería?*. La IA **consulta los datos en el momento** (memoria, CPU,
procesos, batería, sistema, red, análisis de disco, doctor, alertas, historial y último
reporte) y muestra qué consultó (`· consultando memoria…`). Hasta 6 consultas por turno; el
análisis de disco se cachea en la sesión.

**Acciones con gate humano.** La IA solo puede *proponer*; el plan lo calcula el código con
datos reales y se ejecuta únicamente si respondes `si`:

| Acción | Qué hace al confirmar |
|--------|-----------------------|
| `clean_safe` | Borra la lista exacta de items `safe` mostrada (blacklist + audit `approval_mode: chat`) |
| `save_report` | Guarda un reporte nuevo (md, json, html y share) |
| `open_report` | Abre el html del último reporte |
| `export_report` | Copia el último reporte a una carpeta (por defecto `~/Downloads`) |
| `watch_pause` / `watch_resume` / `notifications` | Solo en la TUI; fijan un estado, no lo alternan |

Cualquier otra respuesta cancela. Una sola acción pendiente a la vez; si la IA dice que
"ya lo hizo" sin llamar la acción, no pasa nada. Docker no se gestiona desde el chat.

**Motor.** Ollama local si responde y tiene el modelo; si no, Groq si hay
`GROQ_API_KEY`; si no hay ninguno, el chat explica cómo activar uno.

| Variable | Default | Propósito |
|----------|---------|-----------|
| `MAC_TOOLKIT_CHAT_PROVIDER` | `auto` | `auto`, `ollama` o `groq` |
| `OLLAMA_HOST` | `http://localhost:11434` | Servidor de Ollama |
| `OLLAMA_MODEL` | `qwen2.5` | Modelo con soporte de tools |
| `GROQ_API_KEY` / `GROQ_MODEL` / `GROQ_BASE_URL` | como `doctor` | Motor remoto |

> Privacidad: con **Ollama** nada sale del Mac. Con **Groq** solo salen agregados (cifras
> y, como mucho, el nombre de la app top); tu texto pasa por una redacción que cambia
> rutas, hashes y tu usuario por `[ruta]`, `[hash]` y `[usuario]`, y el chat te avisa cuando
> lo hace. El `doctor` del chat y los reportes que guarda usan siempre el motor heurístico
> local.

### Evidencia — `evidence`

Convierte el historial de la escucha (hasta 7 días) en un informe para adjuntar a un ticket o
a una petición de cambio de equipo. El veredicto muestra sus reglas: cada fila dice qué se midió,
los umbrales de atención y de problema y el resultado.

| Regla | Atención | Problema |
|-------|----------|----------|
| Presión de memoria en aviso o crítica | ≥ 10 % de las muestras | ≥ 25 % |
| Swap usado (promedio) | ≥ 25 % | ≥ 50 % |
| Paginación intensa | ≥ 1 % | ≥ 5 % |
| CPU saturada | ≥ 3 % | ≥ 10 % |
| Disco con poco espacio | alguna muestra | ≥ 10 % |
| Estado térmico en alerta | ≥ 1 % | ≥ 5 % |

- Con menos de 2 días con datos o 480 muestras no concluye: lo dice y explica qué falta.
- El PDF se genera con Chrome, Edge, Brave o Chromium si hay alguno; si no, queda el html
  (imprimible a PDF) y el aviso.
- Guarda en la carpeta de reportes (`evidence_<fecha>`); `--out` copia a una carpeta nueva sin
  sobrescribir. El número de serie solo se lee con `--include-serial`.
- Spec: `docs/specs/2026-12-09-evidence.md`.

### Comandos directos

```bash
# Disk cleanup
mac-toolkit analyze                          # Análisis completo
mac-toolkit analyze --domain dev_caches      # Solo un dominio
mac-toolkit analyze --save                   # Guardar reporte md + json + html (+ share)
mac-toolkit analyze --save --share           # Igual, e imprime las rutas de la variante share
mac-toolkit analyze --open                   # Guardar y abrir el html en el navegador
mac-toolkit analyze --out ~/Downloads        # Guardar y copiar el reporte a Descargas
mac-toolkit clean --execute --mode checklist # Limpieza con checklist (dry-run por defecto)
mac-toolkit full --execute                   # Analizar + guardar + limpiar

# Diagnóstico
mac-toolkit doctor       # Plan de salud priorizado (solo lectura)

# Docker
mac-toolkit docker backup <contenedor>            # Dump de BD (postgres/mysql) a ~/docker-backups/
mac-toolkit docker cleanup --keep a,b             # Dry-run; --execute para borrar
mac-toolkit docker compact                        # Docker.raw: tamaño virtual vs uso real

# Monitors
mac-toolkit battery      # Salud, ciclos, temperatura
mac-toolkit system       # CPU, memoria, swap, estado térmico (Normal/Throttled/Warning/Unknown)
mac-toolkit processes    # Top 10 por CPU y memoria
mac-toolkit memory       # RAM usada (def. Monitor de Actividad), presión, swap, top apps
mac-toolkit cpu          # user/sys/idle (intervalo de 1 s), load por núcleo, núcleos P/E, top apps
mac-toolkit network      # WiFi, estadísticas, conectividad

# Info
mac-toolkit status       # Dominios registrados y niveles de riesgo
mac-toolkit watch          # Modo escucha sin TUI: alertas sostenidas + notificaciones (--no-notify)
mac-toolkit history --since 08:00 --until 10:20   # Qué pasó en un rango (--json)
mac-toolkit report         # Último reporte guardado, formateado
mac-toolkit report --share # Su variante share (sin rutas ni nombres)
mac-toolkit report --list  # Reportes guardados con formatos y variantes
mac-toolkit report --open  # Abrir el html del último reporte
mac-toolkit report --out ~/Downloads          # Copiar el último reporte a una carpeta
mac-toolkit report --share --out ~/Downloads  # Solo la variante share

# Evidencia (informe PDF del estado del equipo)
mac-toolkit evidence                     # Últimos 7 días de la escucha → html + json + pdf
mac-toolkit evidence --days 3 --lang en  # Periodo e idioma (por defecto el de $LANG)
mac-toolkit evidence --share             # Sin número de serie ni nombres de apps
mac-toolkit evidence --include-serial    # Añade el número de serie (opcional)
mac-toolkit evidence --out ~/Downloads   # Copiar a una carpeta nueva; --no-pdf, --open

# Chat con IA
mac-toolkit chat                   # Pregunta y actúa con tu «si» (Ollama local o Groq)
```

## Dominios de análisis (11)

| Dominio | Qué analiza | Riesgo |
|---------|-------------|--------|
| `disk` | Uso APFS del volumen | — |
| `ollama` | Modelos LLM descargados | 🔴 danger |
| `docker` | Imagen virtual Docker.raw | 🔴 danger |
| `dev_caches` | npm, pip, brew caches | 🟢 safe |
| `browser` | Chrome, Safari, Firefox, Edge | 🟢 safe |
| `logs` | Logs del sistema >7 días | 🟢 safe |
| `repos` | node_modules, .venv, __pycache__ | 🟢 safe |
| `xcode` | DerivedData, Simulators, Archives | 🟢/🟡 |
| `downloads` | Archivos grandes, ZIPs, duplicados | 🟡 warn |
| `appsupport` | Application Support >50MB | 🟡 warn |
| `trash` | Papelera ~/.Trash | 🟡 warn |

### Estados térmicos

`system`, el header de la TUI, `doctor` y `mac_system` clasifican `pmset -g therm`
(`internal/monitor/thermal.go`) en cuatro estados:

| Estado | Significado |
|--------|-------------|
| `Normal` | Sin avisos térmicos (o `CPU_Speed_Limit = 100`) |
| `Throttled` | `CPU_Speed_Limit` < 100: el CPU está limitado |
| `Warning` | Hay un nivel de aviso realmente registrado |
| `Unknown` | Salida vacía o irreconocible, o `pmset` falló |

Solo `Throttled` y `Warning` se tratan como alerta; `Normal` y `Unknown` nunca se
pintan ni cuentan como tal. Es lectura pura: no modifica nada del sistema.

## Seguridad

- **Dry-run por defecto** — sin `--execute` nunca borra nada
- **Confirmación final** — con `--execute`, además de la aprobación por modo, se
  exige escribir `si` tras ver el número de elementos y el tamaño total
- **Blacklist** permanente: `/System`, `/usr`, `/bin`, `/sbin`, `/private/var/db`
  (más los bundles `com.apple.dock`, `com.apple.finder`, `com.apple.spotlight`)
- **Preview** antes de borrar con tamaño, riesgo y antigüedad
- **TUI** — analiza y monitorea; solo borra items `safe`, tras selección explícita
  y el modal `si`, con blacklist y audit log
- **`doctor`** — estrictamente solo lectura (CLI, TUI y MCP)
- **MCP** — las tools destructivas usan `dry_run=true` por defecto y exigen opt-in (`MAC_TOOLKIT_MCP_ALLOW_DELETE=1`) + `confirm_plan`
- **Chat con IA** — leer es libre; toda acción la propone la IA, la calcula el código y
  solo se ejecuta con `si` (cualquier otra respuesta cancela). Con Groq solo salen agregados
- **Docker** — `docker cleanup --execute` muestra el plan, exige confirmación `si` y escribe audit log
- **Audit log** JSON por sesión con UUID (`clean` y TUI)

> Garantías completas y verificables (qué es solo lectura, qué requiere
> confirmación, y dónde está en el código): **[docs/SAFETY.md](docs/SAFETY.md)**.

## Modos de aprobación (`--mode`)

- `deal` — resumen total → aprueba por categoría (default)
- `category` — s/N por cada dominio
- `item` — s/N por cada archivo
- `checklist` — selección por números o "all"/"todos"

## Arquitectura

```
mac-toolkit/
├── cmd/              # Cobra CLI (subcomandos, TUI, menú lineal, doctor, MCP)
├── internal/
│   ├── core/         # config, models, runner (goroutines), logger, approval, IsAffirmative
│   ├── analyzer/     # Interfaz + 11 domain analyzers (auto-registrados via init())
│   ├── monitor/      # Interfaz + 6 monitors (battery, system, memory, cpu, processes, network) + parser térmico
│   ├── tui/          # TUI estilo k9s (Bubble Tea): 2 paneles, header en vivo, clean, doctor
│   ├── ai/           # doctor: snapshot sin PII, motor heurístico, cliente Groq, collect
│   ├── chat/         # chat con IA: cliente OpenAI-compatible, motor, redacción, tools, gate
│   ├── watch/        # modo escucha: muestras, reglas, notificaciones, historial
│   ├── docker/       # backup, cleanup y compact de Docker
│   ├── cleaner/      # Blacklist + GenericCleaner
│   └── reporter/     # modelo único de reporte: md, json, html, share, export, audit
├── docs/             # requirements, design, tasks, SAFETY, RELEASE_WORKFLOW, specs/, guías MCP
├── .kiro/            # Skills, agente y steering para Kiro CLI
│   ├── agents/       # mac-toolkit-dev (agente Go dev)
│   ├── skills/       # 6 skills: analyze-domain, add-analyzer, add-monitor,
│   │                 #   toolkit-test, toolkit-build, mac-optimize
│   └── steering/     # Convenciones del proyecto
├── main.go
├── go.mod
└── Makefile
```

## MCP Server — Chat Integration

El toolkit se puede usar como MCP server, exponiendo todas sus capacidades como herramientas invocables desde Kiro, Claude Desktop, o cualquier cliente MCP.

```bash
# Ejecutar como MCP server (stdio)
mac-toolkit mcp
```

### Herramientas MCP disponibles (12)

Fuente: `mcp.AddTool` en `cmd/mcp.go`.

Solo lectura (9) — nunca borran ni escriben:

| Tool | Descripción | Parámetros |
|------|-------------|------------|
| `mac_analyze` | Análisis de disco por dominio o completo | `domain` (opcional) |
| `mac_battery` | Salud de batería, ciclos, temperatura, voltaje | — |
| `mac_system` | CPU, memoria, swap, estado térmico, modelo y chip | — |
| `mac_processes` | Top 10 por CPU y memoria + presión de memoria | — |
| `mac_network` | WiFi, tráfico, conexiones, online | — |
| `mac_status` | Dominios registrados y niveles de riesgo | — |
| `mac_clean_preview` | Preview de limpieza (dry-run seguro) | `domain` (opcional) |
| `mac_docker_compact` | Docker.raw: tamaño virtual vs uso real + instrucciones | — |
| `mac_doctor` | Diagnóstico priorizado (performance / quick wins / revisión); Groq si hay `GROQ_API_KEY`, si no heurístico | `no_ai` (opcional) |

Destructivas (2) — `dry_run=true` por defecto (preview + `plan_digest`). `dry_run=false` solo ejecuta con `MAC_TOOLKIT_MCP_ALLOW_DELETE=1` en el servidor **y** `confirm_plan` = `plan_digest` vigente:

| Tool | Descripción | Parámetros |
|------|-------------|------------|
| `mac_clean_batch` | Borra solo items `safe_to_delete` en varios dominios | `domains` (opcional), `dry_run` (default `true`), `confirm_plan` (requerido con `dry_run=false`) |
| `mac_docker_cleanup` | Elimina recursos Docker excepto los de `keep` | `keep` (requerido), `dry_run` (default `true`), `confirm_plan` (requerido con `dry_run=false`) |

Escritura sin borrado (1) — **sin** parámetro `dry_run`:

| Tool | Descripción | Parámetros |
|------|-------------|------------|
| `mac_docker_backup` | Dump de BD de un contenedor en ejecución (pg_dumpall/mysqldump) a `~/docker-backups/`; no borra nada | `container` (requerido) |

> Recomendación: auto-aprueba en tu cliente solo las 9 de solo lectura. Las 2
> destructivas requieren confirmación explícita del usuario antes de invocarse con
> `dry_run=false`, y `mac_docker_backup` escribe un archivo, así que conviene
> confirmarla también.

**Habilitar borrados por MCP (opt-in).** Sin esto, `dry_run=false` se rechaza. Añade la
variable al `env` del servidor en tu configuración MCP (solo tú puedes; el agente no):

```json
"mac-toolkit": {
  "command": "mac-toolkit",
  "args": ["mcp"],
  "env": { "MAC_TOOLKIT_MCP_ALLOW_DELETE": "1" }
}
```

Flujo: preview → revisas el plan y su `plan_digest` → `dry_run=false` con
`confirm_plan=<plan_digest>`. Si el estado cambió, se rechaza. Cada ejecución real
escribe un audit log (`mcp`). Alternativa en terminal:
`mac-toolkit docker cleanup --keep X --execute` / `mac-toolkit clean --execute`.

### Configurar en Kiro

Desde el directorio `mac-toolkit/`, usa el agente `mac-ops`:

```bash
kiro-cli chat --agent mac-ops
```

O agrega manualmente el MCP server a cualquier agente:

```json
{
  "mcpServers": {
    "mac-toolkit": {
      "command": "mac-toolkit",
      "args": ["mcp"]
    }
  }
}
```

> Si instalaste el binario del release en `$(go env GOPATH)/bin`, asegúrate de tenerlo
> en el `PATH`. Alternativamente usa la ruta absoluta al
> binario, p. ej. `$(go env GOPATH)/bin/mac-toolkit` o, si compilaste con
> `make build`/`make install`, `./bin/toolkit` o `/usr/local/bin/toolkit`.

### Configurar en otros clientes (Claude, VS Code, Cursor, Windsurf, Zed)

El servidor es un binario stdio genérico — cualquier cliente MCP lo lanza con
`command: mac-toolkit`, `args: ["mcp"]`. Ejemplo (Claude Desktop / Cursor, clave `mcpServers`):

```json
{
  "mcpServers": {
    "mac-toolkit": {
      "command": "mac-toolkit",
      "args": ["mcp"]
    }
  }
}
```

VS Code usa la clave `servers` (no `mcpServers`); Claude Code se configura con
`claude mcp add mac-toolkit -- mac-toolkit mcp`.

Guía completa por cliente: **[docs/MCP_CLIENTS.md](docs/MCP_CLIENTS.md)**.

### Ejemplos desde chat

```
> ¿cómo está mi mac?          → mac_system + mac_battery + mac_processes
> analiza el disco             → mac_analyze (todos los dominios)
> qué puedo limpiar            → mac_clean_preview
> revisa los caches de browser → mac_analyze domain=browser
> revisa la red                → mac_network
> diagnostica mi mac           → mac_doctor
```

## Dependencias

- **cobra v1.8.1** — CLI framework
- **go-sdk v1.7.0** — MCP server (Model Context Protocol oficial)
- **bubbletea · lipgloss · bubbles** (charmbracelet) — TUI estilo k9s (`internal/tui/`)
- **promptui** — menú lineal (`mac-toolkit menu`)
- Go stdlib para todo lo demás (exec.Command, filepath.WalkDir, goroutines, net/http)

## Desarrollo

```bash
make all        # lint + test + build
make test       # go test ./...
make build      # go build -o bin/toolkit
make lint       # go vet ./...
```

> **Flujo de contribución y release** (PR → merge → tag → build): ver
> **[docs/RELEASE_WORKFLOW.md](docs/RELEASE_WORKFLOW.md)**. Cada cambio va por PR;
> cada versión se publica con un tag `vX.Y.Z` que dispara GoReleaser.

### Kiro Skills disponibles

| Skill | Descripción |
|-------|-------------|
| `/analyze-domain <d>` | Ejecutar análisis de un dominio |
| `/add-analyzer <name>` | Agregar nuevo analyzer |
| `/add-monitor <name>` | Agregar nuevo monitor |
| `/toolkit-test [pkg]` | Ejecutar tests y analizar fallos |
| `/toolkit-build [release]` | Build completo con verificación |
| `/mac-optimize [clean]` | Análisis completo de optimización |

### Agregar un nuevo analyzer

1. Crear `internal/analyzer/myanalyzer.go` implementando la interfaz `Analyzer`
2. Llamar `Register(&MyAnalyzer{})` en `init()`
3. Se auto-registra — no necesita cambios en ningún otro archivo
4. O usa: `/add-analyzer myanalyzer`

## Tests

```bash
go test ./... -v -count=1
# 282 tests de nivel superior (348 contando subtests) en 11 paquetes con tests:
# cmd, ai, analyzer, chat, cleaner, core, docker, monitor, reporter, tui, watch
```

---

*Mac Toolkit v1.13 — Go CLI + TUI (k9s-style) + modo escucha + chat con IA + `doctor` + MCP para macOS • [arheanja-ops](https://github.com/arheanja-ops)*

Ver [TOOLKIT_GUIDE.md](TOOLKIT_GUIDE.md) para documentación completa: configuración MCP en Kiro Desktop/CLI, herramientas disponibles, seguridad, skills, y guía de extensibilidad.
