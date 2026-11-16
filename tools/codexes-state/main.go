// codexes-state reads tmux pane metadata on stdin and emits pane ID/state TSV.
// It only reads the existing daemon: never starts, resumes, or subscribes to threads.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/websocket"
)

type pane struct{ id, cwd, title string }
type thread struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Cwd            string  `json:"cwd"`
	ParentThreadID *string `json:"parentThreadId"`
	Status         struct {
		Type        string   `json:"type"`
		ActiveFlags []string `json:"activeFlags"`
	} `json:"status"`
}

type rpc struct {
	conn   *websocket.Conn
	nextID int
}

func (r *rpc) call(method string, params, result any) error {
	r.nextID++
	request := map[string]any{"id": r.nextID, "method": method, "params": params}
	if err := websocket.JSON.Send(r.conn, request); err != nil {
		return err
	}
	for {
		var response struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := websocket.JSON.Receive(r.conn, &response); err != nil {
			return err
		}
		// Notifications may arrive before the response. Do not answer server requests.
		if response.ID != r.nextID {
			continue
		}
		if len(response.Error) != 0 {
			return fmt.Errorf("%s: %s", method, response.Error)
		}
		return json.Unmarshal(response.Result, result)
	}
}

func readThreads(home string) ([]thread, error) {
	socket := filepath.Join(home, "app-server-control", "app-server-control.sock")
	conn, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// Bound the entire snapshot, including handshake and all RPC responses.
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	config, err := websocket.NewConfig("ws://localhost/", "http://localhost/")
	if err != nil {
		return nil, err
	}
	ws, err := websocket.NewClient(config, conn)
	if err != nil {
		return nil, err
	}
	ws.MaxPayloadBytes = 4 << 20
	r := rpc{conn: ws}
	var initialized json.RawMessage
	if err := r.call("initialize", map[string]any{"clientInfo": map[string]string{"name": "codexes", "version": "1"}}, &initialized); err != nil {
		return nil, err
	}
	if err := websocket.JSON.Send(ws, map[string]string{"method": "initialized"}); err != nil {
		return nil, err
	}
	var threads []thread
	cursor := ""
	for {
		var loaded struct {
			Data       []string `json:"data"`
			NextCursor string   `json:"nextCursor"`
		}
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		if err := r.call("thread/loaded/list", params, &loaded); err != nil {
			return nil, err
		}
		for _, id := range loaded.Data {
			var response struct {
				Thread thread `json:"thread"`
			}
			if err := r.call("thread/read", map[string]any{"threadId": id}, &response); err != nil {
				return nil, err
			}
			if response.Thread.ParentThreadID == nil && response.Thread.Status.Type != "notLoaded" {
				threads = append(threads, response.Thread)
			}
		}
		if loaded.NextCursor == "" {
			break
		}
		if loaded.NextCursor == cursor {
			return nil, fmt.Errorf("repeated loaded thread cursor")
		}
		cursor = loaded.NextCursor
	}
	return threads, nil
}

func state(t thread) string {
	if t.Status.Type == "active" {
		// Waiting on a question takes priority when both flags are present.
		for _, flag := range t.Status.ActiveFlags {
			if flag == "waitingOnUserInput" {
				return "question"
			}
		}
		for _, flag := range t.Status.ActiveFlags {
			if flag == "waitingOnApproval" {
				return "approval"
			}
		}
		return "running"
	}
	switch t.Status.Type {
	case "idle":
		return "idle"
	case "systemError":
		return "error"
	}
	return "unknown"
}

func titleName(title string) string {
	// Codex's default title is "[activity] thread name | project".
	if first, rest, ok := strings.Cut(title, " "); ok {
		runes := []rune(first)
		// Activity can be a spinner or a waiting/error symbol, sometimes
		// followed by an emoji variation selector.
		if len(runes) == 2 && runes[1] == 0xfe0f {
			runes = runes[:1]
		}
		if len(runes) == 1 && (unicode.IsSymbol(runes[0]) || runes[0] == '?' || runes[0] == '!') {
			title = rest
		}
	}
	name, _, _ := strings.Cut(title, " | ")
	return name
}

func match(p pane, panes []pane, threads []thread) *thread {
	// A configured terminal title containing thread-id gives an exact association.
	var matches []*thread
	for i := range threads {
		t := &threads[i]
		for _, word := range strings.Fields(p.title) {
			if word == t.ID {
				matches = append(matches, t)
				break
			}
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	if len(matches) > 1 {
		return nil
	}
	for i := range threads {
		t := &threads[i]
		if t.Cwd == p.cwd && t.Name != "" && t.Name == titleName(p.title) {
			matches = append(matches, t)
		}
	}
	if len(matches) == 1 {
		// Two panes with the same title are ambiguous even if only one thread matches.
		for _, other := range panes {
			if other.id != p.id && other.cwd == p.cwd && titleName(other.title) == titleName(p.title) {
				return nil
			}
		}
		return matches[0]
	}
	if len(matches) > 1 {
		return nil
	}
	for _, other := range panes {
		if other.id != p.id && other.cwd == p.cwd {
			return nil
		}
	}
	for i := range threads {
		if threads[i].Cwd == p.cwd {
			matches = append(matches, &threads[i])
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return nil
}

func run(input io.Reader, output io.Writer) error {
	var panes []pane
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		fields := strings.SplitN(scanner.Text(), "\t", 3)
		if len(fields) != 3 {
			return fmt.Errorf("expected pane ID, cwd, and title")
		}
		panes = append(panes, pane{fields[0], fields[1], fields[2]})
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if len(panes) == 0 {
		return nil
	}
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		home = filepath.Join(userHome, ".codex")
	}
	threads, err := readThreads(home)
	if err != nil {
		return err
	}
	for _, p := range panes {
		s, name := "unknown", ""
		if t := match(p, panes, threads); t != nil {
			s = state(*t)
			// Keep names on one line without introducing TSV field separators.
			name = strings.Join(strings.Fields(t.Name), " ")
		}
		fmt.Fprintf(output, "%s\t%s\t%s\n", p.id, s, name)
	}
	return nil
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "codexes-state:", err)
		os.Exit(1)
	}
}
