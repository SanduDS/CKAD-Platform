package api

import (
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ckad-practice/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const TerminalsNamespace = "ckad-terminals"

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type TerminalHandler struct {
	sessionService *service.SessionService
}

func NewTerminalHandler(sessionService *service.SessionService) *TerminalHandler {
	return &TerminalHandler{sessionService: sessionService}
}

func (h *TerminalHandler) HandleWebSocket(c *gin.Context) {
	sessionIDStr := c.Param("session_id")
	sessionID, err := uuid.Parse(sessionIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid session ID"})
		return
	}

	_, namespace, err := h.sessionService.GetToken(sessionID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("[Terminal] WebSocket upgrade failed: %v", err)
		return
	}

	podName := "terminal-" + sessionIDStr[:8]

	// Wait for pod to be ready
	for i := 0; i < 20; i++ {
		cmd := exec.Command("kubectl", "get", "pod", podName, "-n", TerminalsNamespace, "-o", "jsonpath={.status.phase}")
		if out, err := cmd.Output(); err == nil && string(out) == "Running" {
			break
		}
		time.Sleep(time.Second)
	}

	h.runShell(conn, podName, namespace)
}

type shellSession struct {
	conn      *websocket.Conn
	podName   string
	namespace string
	mu        sync.Mutex
	line      []rune  // Current line as runes (for unicode support)
	cursor    int     // Cursor position in line
	history   []string
	histIdx   int
}

func (h *TerminalHandler) runShell(conn *websocket.Conn, podName, namespace string) {
	defer conn.Close()

	s := &shellSession{
		conn:      conn,
		podName:   podName,
		namespace: namespace,
		line:      []rune{},
		cursor:    0,
		history:   []string{},
		histIdx:   0,
	}

	// Welcome message
	s.write("\033[2J\033[H")
	s.write("\r\n\033[1;36m╔════════════════════════════════════════════════════════════╗\033[0m\r\n")
	s.write("\033[1;36m║\033[0m          \033[1;32mCKAD Practice Lab Terminal\033[0m                      \033[1;36m║\033[0m\r\n")
	s.write("\033[1;36m╠════════════════════════════════════════════════════════════╣\033[0m\r\n")
	s.write(fmt.Sprintf("\033[1;36m║\033[0m  Namespace: \033[1;33m%-45s\033[0m\033[1;36m║\033[0m\r\n", namespace))
	s.write("\033[1;36m║\033[0m  Commands: kubectl, k (alias), vim, nano                   \033[1;36m║\033[0m\r\n")
	s.write("\033[1;36m║\033[0m  Type '\033[1;33mhelp\033[0m' for tips, use ←→ to navigate                 \033[1;36m║\033[0m\r\n")
	s.write("\033[1;36m╚════════════════════════════════════════════════════════════╝\033[0m\r\n\r\n")
	s.showPrompt()

	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			return
		}
		s.handleInput(msg)
	}
}

func (s *shellSession) write(data string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conn.WriteMessage(websocket.TextMessage, []byte(data))
}

func (s *shellSession) prompt() string {
	return fmt.Sprintf("\033[1;32m[ckad@%s]\033[0m$ ", s.namespace)
}

func (s *shellSession) showPrompt() {
	s.write(s.prompt())
}

func (s *shellSession) redrawLine() {
	// Move to start of line, clear it, show prompt and current line
	s.write("\r\033[K")
	s.write(s.prompt())
	s.write(string(s.line))
	// Move cursor to correct position
	if s.cursor < len(s.line) {
		// Move cursor back from end to cursor position
		s.write(fmt.Sprintf("\033[%dD", len(s.line)-s.cursor))
	}
}

func (s *shellSession) handleInput(data []byte) {
	i := 0
	for i < len(data) {
		b := data[i]

		// Check for escape sequences
		if b == 27 && i+2 < len(data) && data[i+1] == '[' {
			switch data[i+2] {
			case 'A': // Up arrow - history
				i += 3
				if s.histIdx > 0 {
					s.histIdx--
					s.line = []rune(s.history[s.histIdx])
					s.cursor = len(s.line)
					s.redrawLine()
				}
				continue
			case 'B': // Down arrow - history
				i += 3
				if s.histIdx < len(s.history) {
					s.histIdx++
					if s.histIdx < len(s.history) {
						s.line = []rune(s.history[s.histIdx])
					} else {
						s.line = []rune{}
					}
					s.cursor = len(s.line)
					s.redrawLine()
				}
				continue
			case 'C': // Right arrow
				i += 3
				if s.cursor < len(s.line) {
					s.cursor++
					s.write("\033[C") // Move cursor right
				}
				continue
			case 'D': // Left arrow
				i += 3
				if s.cursor > 0 {
					s.cursor--
					s.write("\033[D") // Move cursor left
				}
				continue
			case 'H': // Home
				i += 3
				if s.cursor > 0 {
					s.write(fmt.Sprintf("\033[%dD", s.cursor))
					s.cursor = 0
				}
				continue
			case 'F': // End
				i += 3
				if s.cursor < len(s.line) {
					s.write(fmt.Sprintf("\033[%dC", len(s.line)-s.cursor))
					s.cursor = len(s.line)
				}
				continue
			case '3': // Delete key (ESC [ 3 ~)
				if i+3 < len(data) && data[i+3] == '~' {
					i += 4
					if s.cursor < len(s.line) {
						// Delete character at cursor
						s.line = append(s.line[:s.cursor], s.line[s.cursor+1:]...)
						s.redrawLine()
					}
					continue
				}
			}
			// Unknown escape sequence, skip
			i += 3
			continue
		}

		switch b {
		case '\r', '\n': // Enter
			s.write("\r\n")
			cmd := strings.TrimSpace(string(s.line))
			if cmd != "" {
				s.history = append(s.history, cmd)
				s.histIdx = len(s.history)
				s.execCommand(cmd)
			}
			s.line = []rune{}
			s.cursor = 0
			s.showPrompt()

		case 127, 8: // Backspace
			if s.cursor > 0 {
				// Remove character before cursor
				s.line = append(s.line[:s.cursor-1], s.line[s.cursor:]...)
				s.cursor--
				s.redrawLine()
			}

		case 1: // Ctrl+A - go to start
			if s.cursor > 0 {
				s.write(fmt.Sprintf("\033[%dD", s.cursor))
				s.cursor = 0
			}

		case 5: // Ctrl+E - go to end
			if s.cursor < len(s.line) {
				s.write(fmt.Sprintf("\033[%dC", len(s.line)-s.cursor))
				s.cursor = len(s.line)
			}

		case 3: // Ctrl+C
			s.line = []rune{}
			s.cursor = 0
			s.write("^C\r\n")
			s.showPrompt()

		case 4: // Ctrl+D
			if len(s.line) == 0 {
				s.write("\r\n\033[33mClose browser tab to exit.\033[0m\r\n")
				s.showPrompt()
			}

		case 11: // Ctrl+K - delete to end of line
			if s.cursor < len(s.line) {
				s.line = s.line[:s.cursor]
				s.redrawLine()
			}

		case 12: // Ctrl+L - clear screen
			s.write("\033[2J\033[H")
			s.showPrompt()
			s.write(string(s.line))
			if s.cursor < len(s.line) {
				s.write(fmt.Sprintf("\033[%dD", len(s.line)-s.cursor))
			}

		case 21: // Ctrl+U - delete to start of line
			if s.cursor > 0 {
				s.line = s.line[s.cursor:]
				s.cursor = 0
				s.redrawLine()
			}

		case 23: // Ctrl+W - delete word before cursor
			if s.cursor > 0 {
				// Find start of word
				newCursor := s.cursor - 1
				for newCursor > 0 && s.line[newCursor-1] == ' ' {
					newCursor--
				}
				for newCursor > 0 && s.line[newCursor-1] != ' ' {
					newCursor--
				}
				s.line = append(s.line[:newCursor], s.line[s.cursor:]...)
				s.cursor = newCursor
				s.redrawLine()
			}

		default:
			if b >= 32 && b < 127 {
				// Insert character at cursor position
				r := rune(b)
				newLine := make([]rune, len(s.line)+1)
				copy(newLine[:s.cursor], s.line[:s.cursor])
				newLine[s.cursor] = r
				copy(newLine[s.cursor+1:], s.line[s.cursor:])
				s.line = newLine
				s.cursor++

				// Redraw from cursor position
				s.write(string(s.line[s.cursor-1:]))
				if s.cursor < len(s.line) {
					s.write(fmt.Sprintf("\033[%dD", len(s.line)-s.cursor))
				}
			}
		}
		i++
	}
}

func (s *shellSession) execCommand(cmdStr string) {
	switch cmdStr {
	case "clear":
		s.write("\033[2J\033[H")
		return
	case "help":
		s.write("\r\n\033[1;33m━━━ CKAD Practice Lab Help ━━━\033[0m\r\n\r\n")
		s.write("\033[1;36mKubectl Commands:\033[0m\r\n")
		s.write("  kubectl get pods              List pods\r\n")
		s.write("  kubectl get all               List all resources\r\n")
		s.write("  kubectl get nodes             List cluster nodes\r\n")
		s.write("  kubectl run NAME --image=IMG  Create a pod\r\n")
		s.write("  kubectl create deploy NAME    Create deployment\r\n")
		s.write("  kubectl apply -f FILE         Apply YAML file\r\n")
		s.write("  kubectl describe TYPE NAME    Describe resource\r\n")
		s.write("  kubectl logs POD              View pod logs\r\n")
		s.write("  kubectl exec -it POD -- CMD   Execute in pod\r\n")
		s.write("  kubectl delete TYPE NAME      Delete resource\r\n")
		s.write("\r\n\033[1;36mNavigation:\033[0m\r\n")
		s.write("  ←/→        Move cursor left/right\r\n")
		s.write("  ↑/↓        Command history\r\n")
		s.write("  Ctrl+A     Go to start of line\r\n")
		s.write("  Ctrl+E     Go to end of line\r\n")
		s.write("  Ctrl+U     Delete to start\r\n")
		s.write("  Ctrl+K     Delete to end\r\n")
		s.write("  Ctrl+W     Delete word\r\n")
		s.write("  Ctrl+C     Cancel line\r\n")
		s.write("  Ctrl+L     Clear screen\r\n")
		s.write("\r\n\033[1;36mAliases:\033[0m\r\n")
		s.write("  k          Short for kubectl\r\n")
		s.write("\r\n")
		return
	case "exit", "logout":
		s.write("\033[33mClose browser tab to exit session.\033[0m\r\n")
		return
	}

	// Handle k alias
	if cmdStr == "k" {
		cmdStr = "kubectl"
	} else if strings.HasPrefix(cmdStr, "k ") {
		cmdStr = "kubectl " + cmdStr[2:]
	}

	// Execute command in terminal pod
	escapedCmd := strings.ReplaceAll(cmdStr, "'", "'\"'\"'")
	shellCmd := fmt.Sprintf("export KUBECONFIG=/tmp/.kube/config && %s", escapedCmd)

	cmd := exec.Command("kubectl", "exec", "-i", "-n", TerminalsNamespace, s.podName,
		"--", "/bin/sh", "-c", shellCmd)

	output, _ := cmd.CombinedOutput()

	outputStr := strings.ReplaceAll(string(output), "\n", "\r\n")
	if outputStr != "" {
		s.write(outputStr)
		if !strings.HasSuffix(outputStr, "\r\n") {
			s.write("\r\n")
		}
	}
}
