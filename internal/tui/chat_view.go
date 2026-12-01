package tui

import (
	"context"
	"net/http"
	"os"
	"strings"

	"github.com/arheanja-ops/mac-toolkit/internal/chat"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// chatSessionFn picks the engine and opens the session. It probes Ollama
// (about a second at most), so it runs off the event loop. Tests inject a
// session with a scripted engine.
var chatSessionFn = func() (*chat.Session, error) {
	p, err := chat.SelectProvider(context.Background(), os.Getenv, &http.Client{})
	if err != nil {
		return nil, err
	}
	return chat.NewSession(p, chat.NewToolbox(chat.DefaultDeps(watchEngine), p.Remote, true)), nil
}

type chatReadyMsg struct {
	s   *chat.Session
	err error
}

type chatReplyMsg struct {
	reply chat.Reply
	err   error
}

// enterChat opens the chat panel (key i, or CHAT → Assistant). The session is
// created once and kept: Esc goes back to the menu without losing it.
func (m model) enterChat() (tea.Model, tea.Cmd) {
	m.mode = chatMode
	if m.chat != nil || m.chatErr != "" || m.chatBusy {
		return m, nil
	}
	m.chatBusy = true
	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		s, err := chatSessionFn()
		return chatReadyMsg{s: s, err: err}
	})
}

func (m model) onChatReady(msg chatReadyMsg) model {
	m.chatBusy = false
	if msg.err != nil {
		m.chatErr = msg.err.Error()
		return m
	}
	m.chat = msg.s
	return m
}

func (m model) onChatReply(msg chatReplyMsg) model {
	m.chatBusy = false
	m.chatPlan = msg.reply.Pending
	m.chatLog = append(m.chatLog, msg.reply.ToolLines...)
	for _, n := range msg.reply.Notes {
		m.chatLog = append(m.chatLog, "· "+n)
	}
	if msg.err != nil {
		m.chatLog = append(m.chatLog, "✗ "+msg.err.Error())
		return m
	}
	if t := msg.reply.Text; t != "" {
		m.chatLog = append(m.chatLog, "IA> "+t)
	}
	return m
}

// onChatKey owns the keyboard in chatMode: every printable key goes to the
// input, so the menu shortcuts never fire while typing. Ctrl+C still quits.
func (m model) onChatKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc:
		m.mode = normalMode
		return m, nil
	case tea.KeyEnter:
		return m.sendChat()
	case tea.KeyBackspace:
		if r := []rune(m.chatInput); len(r) > 0 {
			m.chatInput = string(r[:len(r)-1])
		}
	case tea.KeyRunes, tea.KeySpace:
		m.chatInput += string(msg.Runes)
	}
	return m, nil
}

func (m model) sendChat() (tea.Model, tea.Cmd) {
	if m.chat == nil || m.chatBusy {
		return m, nil
	}
	text := strings.TrimSpace(m.chatInput)
	switch text {
	case "/limpiar":
		m.chat.Reset()
		m.chatLog, m.chatInput, m.chatPlan = nil, "", nil
		return m, nil
	case "/ayuda", "/?":
		m.chatLog = append(m.chatLog, "· "+strings.ReplaceAll(chat.HelpText(), "\n", "\n· "))
		m.chatInput = ""
		return m, nil
	case "/motor":
		m.chatLog = append(m.chatLog, "· IA: "+m.chat.Provider().Label())
		m.chatInput = ""
		return m, nil
	case "":
		if m.chatPlan == nil {
			return m, nil
		}
	}
	m.chatLog = append(m.chatLog, "tú> "+text)
	m.chatInput = ""
	m.chatBusy = true
	s := m.chat
	if p, ok := chat.ExpandCommand(text); ok {
		text = p
	}
	return m, tea.Batch(m.spinner.Tick, func() tea.Msg {
		r, err := s.Send(context.Background(), text)
		return chatReplyMsg{reply: r, err: err}
	})
}

const chatGate = "Escribe «si» y ⏎ para ejecutar; cualquier otra cosa cancela."

var (
	chatUserStyle = lipgloss.NewStyle().Foreground(accent).Bold(true)
	chatToolStyle = lipgloss.NewStyle().Foreground(textFaint)
	chatOKStyle   = lipgloss.NewStyle().Foreground(riskSafe)
	chatErrStyle  = lipgloss.NewStyle().Foreground(riskDanger)
)

// wrapLines wraps s to w cells and returns its lines, each bounded to w.
func wrapLines(s string, w int) []string {
	out := strings.Split(lipgloss.NewStyle().Width(w).Render(s), "\n")
	for i, l := range out {
		out[i] = truncateToWidth(strings.TrimRight(l, " "), w)
	}
	return out
}

// renderChatLine styles one log entry by its prefix and wraps it.
func renderChatLine(l string, w int) []string {
	if strings.HasPrefix(l, "IA> ") {
		return renderIA(strings.TrimPrefix(l, "IA> "), w)
	}
	style := lipgloss.NewStyle()
	switch {
	case strings.HasPrefix(l, "tú> "):
		style = chatUserStyle
	case strings.HasPrefix(l, "· ✓"), strings.HasPrefix(l, "✓"):
		style = chatOKStyle
	case strings.HasPrefix(l, "· ✗"), strings.HasPrefix(l, "✗"):
		style = chatErrStyle
	case strings.HasPrefix(l, "· "):
		style = chatToolStyle
	}
	lines := wrapLines(l, w)
	for i := range lines {
		lines[i] = style.Render(lines[i])
	}
	return lines
}

// renderPlan draws the pending plan in a box with the color of its risk and
// the fixed gate text. Its content is computed by the code, never the model.
func renderPlan(p *chat.Plan, w int) []string {
	inner := max(w-4, 10)
	body := []string{lipgloss.NewStyle().Bold(true).Render("Plan")}
	for _, l := range p.Lines {
		body = append(body, wrapLines(l, inner)...)
	}
	body = append(body, wrapLines(chatGate, inner)...)
	color := riskSafe
	if p.Risk == "warn" {
		color = riskWarn
	}
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(color).
		Padding(0, 1).Width(max(w-2, 12)).Render(strings.Join(body, "\n"))
	return strings.Split(box, "\n")
}

// renderChat is the chat panel: engine header, the tail of the conversation
// that fits, the pending plan and the input line. errText replaces the input
// when no engine is available.
func renderChat(log []string, pending *chat.Plan, input string, busy bool, label, errText string, w, h int) string {
	head := []string{hdrLabelStyle.Render(truncateToWidth("IA: "+label, w)), rule(w)}
	var foot []string
	if pending != nil {
		foot = append(foot, renderPlan(pending, w)...)
	}
	foot = append(foot, rule(w))
	switch {
	case errText != "":
		foot = append(foot, wrapLines(errText, w)...)
	case busy:
		foot = append(foot, chatToolStyle.Render("· pensando…"))
	default:
		line := "> " + input + "_"
		if r := []rune(line); len(r) > w {
			line = string(r[len(r)-w:])
		}
		foot = append(foot, line)
	}

	var body []string
	if len(log) == 0 && errText == "" {
		body = wrapLines("Pregunta por memoria, CPU, disco, alertas o reportes. Para actuar te mostraré un plan y solo se ejecuta con «si». Escribe /ayuda para ver los atajos (/memoria, /cpu, /disco, /reporte…). Esc vuelve al menú.", w)
		for i := range body {
			body[i] = chatToolStyle.Render(body[i])
		}
	}
	for _, l := range log {
		body = append(body, renderChatLine(l, w)...)
	}
	room := max(h-len(head)-len(foot), 1)
	if len(body) > room {
		body = body[len(body)-room:]
	}
	return strings.Join(append(append(head, body...), foot...), "\n")
}

// chatLabel is the header text of the panel.
func (m model) chatLabel() string {
	switch {
	case m.chat != nil:
		return m.chat.Provider().Label()
	case m.chatErr != "":
		return "sin motor"
	default:
		return "conectando…"
	}
}

func (m model) chatDetail(rightW, bodyH int) string {
	w := usableWidth(rightW)
	return padLines(renderChat(m.chatLog, m.chatPlan, m.chatInput, m.chatBusy, m.chatLabel(), m.chatErr, w, bodyH))
}
