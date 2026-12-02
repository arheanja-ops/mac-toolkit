package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/arheanja-ops/mac-toolkit/internal/chat"

	"github.com/spf13/cobra"
)

var chatProvider string

var chatCmd = &cobra.Command{
	Use:   "chat",
	Short: "Chat with an AI assistant about this Mac (actions need your «si»)",
	Long: "Ask about memory, CPU, disk, alerts or reports in plain Spanish. The assistant " +
		"reads data on demand and can propose actions (clean safe items, save, open or export " +
		"a report); nothing runs until you answer «si». Engine: local Ollama when available " +
		"(OLLAMA_MODEL, default qwen2.5), else Groq (GROQ_API_KEY), which only receives " +
		"aggregated, redacted data. Exit with /salir or Ctrl+D.",
	RunE: func(cmd *cobra.Command, args []string) error {
		env := os.Getenv
		if chatProvider != "" {
			env = func(k string) string {
				if k == "MAC_TOOLKIT_CHAT_PROVIDER" {
					return chatProvider
				}
				return os.Getenv(k)
			}
		}
		p, err := chat.SelectProvider(cmd.Context(), env, http.DefaultClient)
		if err != nil {
			fmt.Fprintln(cmd.OutOrStdout(), err.Error())
			return nil
		}
		s := chat.NewSession(p, chat.NewToolbox(chat.DefaultDeps(nil), p.Remote, false))
		return runChatREPL(cmd.InOrStdin(), cmd.OutOrStdout(), s)
	},
}

func init() {
	chatCmd.Flags().StringVar(&chatProvider, "provider", "", "engine: auto, ollama or groq (overrides MAC_TOOLKIT_CHAT_PROVIDER)")
	rootCmd.AddCommand(chatCmd)
}

const chatGateLine = "Escribe «si» para ejecutar o «no» para cancelar."

// runChatREPL reads one message per line and prints the assistant's replies.
// A pending plan is printed by the code and only «si» executes it (the session
// enforces it); EOF with a pending plan leaves it unexecuted.
func runChatREPL(in io.Reader, out io.Writer, s *chat.Session) error {
	fmt.Fprintf(out, "mac-toolkit chat · IA: %s\n/ayuda lista los atajos (/memoria, /reporte…) · /motor, /limpiar, /salir (o Ctrl+D)\n\n", s.Provider().Label())
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64*1024), 64*1024)
	for {
		fmt.Fprint(out, "tú> ")
		if !sc.Scan() {
			fmt.Fprintln(out)
			if s.Pending() != nil {
				fmt.Fprintln(out, "· plan cancelado, sin ejecutar")
			}
			return sc.Err()
		}
		line := strings.TrimSpace(sc.Text())
		switch line {
		case "/salir":
			if s.Pending() != nil {
				fmt.Fprintln(out, "· plan cancelado, sin ejecutar")
			}
			return nil
		case "/motor":
			fmt.Fprintln(out, "· IA: "+s.Provider().Label())
			continue
		case "/limpiar":
			s.Reset()
			fmt.Fprintln(out, "· Conversación borrada")
			continue
		case "/ayuda", "/?":
			fmt.Fprintln(out, chat.HelpText())
			continue
		case "":
			if s.Pending() == nil {
				continue
			}
		}
		if p, ok := chat.ExpandCommand(line); ok {
			line = p
		}
		fmt.Fprintln(out, "· pensando…")
		r, err := s.Send(context.Background(), line)
		for _, l := range r.ToolLines {
			fmt.Fprintln(out, l)
		}
		for _, n := range r.Notes {
			fmt.Fprintln(out, "· "+n)
		}
		if err != nil {
			fmt.Fprintln(out, "✗ "+friendlyChatError(err))
			continue
		}
		if r.Text != "" {
			fmt.Fprintln(out, "IA> "+chat.Plain(r.Text))
		}
		if p := r.Pending; p != nil {
			fmt.Fprintln(out, "┌ Plan")
			for _, l := range p.Lines {
				fmt.Fprintln(out, "│ "+l)
			}
			fmt.Fprintln(out, "└ "+chatGateLine)
		}
		fmt.Fprintln(out)
	}
}

func friendlyChatError(err error) string {
	if errors.Is(err, context.Canceled) {
		return "cancelado"
	}
	return err.Error()
}
