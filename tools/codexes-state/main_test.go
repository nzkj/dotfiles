package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/net/websocket"
)

func testThread(id, name, cwd, kind string, flags ...string) thread {
	t := thread{ID: id, Name: name, Cwd: cwd}
	t.Status.Type = kind
	t.Status.ActiveFlags = flags
	return t
}

func TestState(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		flags []string
		want  string
	}{
		{"active", nil, "running"},
		{"active", []string{"waitingOnApproval"}, "approval"},
		{"active", []string{"waitingOnUserInput"}, "question"},
		{"active", []string{"waitingOnApproval", "waitingOnUserInput"}, "question"},
		{"idle", nil, "idle"}, {"systemError", nil, "error"}, {"notLoaded", nil, "unknown"}, {"future", nil, "unknown"},
	} {
		if got := state(testThread("", "", "", tc.kind, tc.flags...)); got != tc.want {
			t.Errorf("%s %v: got %s, want %s", tc.kind, tc.flags, got, tc.want)
		}
	}
}

func TestMatch(t *testing.T) {
	threads := []thread{testThread("id-a", "First task", "/repo", "active"), testThread("id-b", "Second task", "/repo", "idle")}
	panes := []pane{{"%5", "/repo", "⠦ First task | repo"}, {"%9", "/repo", "Second task | repo"}}
	for i, p := range panes {
		got := match(p, panes, threads)
		if got == nil || got.ID != threads[i].ID {
			t.Fatalf("pane %s matched %v", p.id, got)
		}
	}
	t.Run("waiting title", func(t *testing.T) {
		for _, activity := range []string{"?", "!", "⏸️"} {
			p := pane{"%5", "/repo", activity + " First task | repo"}
			if got := match(p, panes, threads); got == nil || got.ID != "id-a" {
				t.Errorf("%s matched %v", activity, got)
			}
		}
	})
	t.Run("ambiguous directory", func(t *testing.T) {
		p := pane{"%5", "/repo", "repo"}
		if match(p, []pane{p}, threads) != nil {
			t.Fatal("guessed between threads with the same cwd")
		}
	})
	t.Run("duplicate names", func(t *testing.T) {
		duplicate := append([]thread{}, threads...)
		duplicate[1].Name = duplicate[0].Name
		if match(panes[0], panes, duplicate) != nil {
			t.Fatal("guessed between duplicate thread names")
		}
	})
	t.Run("duplicate pane titles", func(t *testing.T) {
		duplicate := append([]pane{}, panes...)
		duplicate[1].title = duplicate[0].title
		if match(duplicate[0], duplicate, threads) != nil {
			t.Fatal("assigned one thread to ambiguous panes")
		}
	})
	t.Run("explicit thread ID", func(t *testing.T) {
		p := pane{"%5", "/repo", "id-b"}
		if got := match(p, panes, threads); got == nil || got.ID != "id-b" {
			t.Fatalf("explicit ID matched %v", got)
		}
	})
	t.Run("unique directory", func(t *testing.T) {
		p := pane{"%5", "/repo", "old terminal title"}
		if got := match(p, []pane{p}, threads[:1]); got == nil || got.ID != "id-a" {
			t.Fatalf("unique directory matched %v", got)
		}
	})
	t.Run("multiple panes prevent directory fallback", func(t *testing.T) {
		p := pane{"%5", "/repo", "old terminal title"}
		if match(p, append(panes, p), threads[:1]) != nil {
			t.Fatal("guessed between panes")
		}
	})
}

func TestReadThreads(t *testing.T) {
	// Short paths are necessary for macOS's Unix socket path limit.
	home, err := os.MkdirTemp("/tmp", "codexes-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	dir := filepath.Join(home, "app-server-control")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(dir, "app-server-control.sock"))
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		for {
			var request struct {
				ID     int            `json:"id"`
				Method string         `json:"method"`
				Params map[string]any `json:"params"`
			}
			if websocket.JSON.Receive(ws, &request) != nil {
				return
			}
			var result any
			switch request.Method {
			case "initialize":
				result = map[string]any{}
			case "initialized":
				continue
			case "thread/loaded/list":
				if cursor, ok := request.Params["cursor"]; ok {
					if cursor != "next" {
						t.Error("invalid pagination cursor")
					}
					result = map[string]any{"data": []string{"child", "unloaded"}, "nextCursor": nil}
				} else {
					result = map[string]any{"data": []string{"root"}, "nextCursor": "next"}
				}
			case "thread/read":
				id := request.Params["threadId"].(string)
				tr := testThread(id, "Task", "/repo", "active", "waitingOnUserInput")
				if id == "child" {
					parent := "root"
					tr.ParentThreadID = &parent
				}
				if id == "unloaded" {
					tr.Status.Type = "notLoaded"
				}
				result = map[string]any{"thread": tr}
			default:
				t.Errorf("unexpected or mutating method %s", request.Method)
				return
			}
			// Real daemons send notifications between requests and replies.
			websocket.JSON.Send(ws, map[string]any{"method": "thread/status/changed", "params": map[string]any{}})
			websocket.JSON.Send(ws, map[string]any{"id": request.ID, "result": result})
		}
	})}
	go server.Serve(listener)
	defer server.Close()
	threads, err := readThreads(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) != 1 || threads[0].ID != "root" || state(threads[0]) != "question" {
		b, _ := json.Marshal(threads)
		t.Fatalf("unexpected threads: %s", b)
	}
}
