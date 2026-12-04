package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AirCommand-AI/ac-cli/internal/credentials"
	sup "github.com/AirCommand-AI/ac-cli/internal/supervisor"
)

// One Claude Code session holding two attached agents: each listener must get
// its own agent, and one the person stopped or removed must stay stopped.
func TestSessionWithTwoAttachedAgents(t *testing.T) {
	home := t.TempDir()
	m := sup.New(home, "pi", "aircom", nil, nil)
	agents := []struct{ id, name, workstream string }{
		{"agm_caches", "caches-lead", "328"},
		{"agm_traffic", "traffic-counters-lead", "799"},
	}
	for _, a := range agents {
		if err := credentials.NewStore(home).Save(credentials.Credential{AgentID: a.id, WorkstreamCode: a.workstream, APIToken: "token", SocketKey: "key", SocketAddress: "ac:" + a.id}); err != nil {
			t.Fatal(err)
		}
	}
	l, err := net.Listen("unix", filepath.Join(shortSocketDir(t), "s.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go serveConnection(ctx, c, m, time.Now(), "test", "", os.Getpid(), cancel, &atomic.Bool{}, nil)
		}
	}()
	open := func() (net.Conn, *bufio.Reader) {
		c, e := net.Dial("unix", l.Addr().String())
		if e != nil {
			t.Fatal(e)
		}
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		return c, bufio.NewReader(c)
	}
	call := func(c net.Conn, r *bufio.Reader, req Request) map[string]any {
		t.Helper()
		if e := json.NewEncoder(c).Encode(req); e != nil {
			t.Fatal(e)
		}
		return readLine(t, r)
	}
	pid, start := os.Getpid(), sup.SessionProcessStart(os.Getpid())
	for _, a := range agents {
		c, r := open()
		if got := call(c, r, Request{Op: "agent.claim", AgentID: a.id, Workstream: a.workstream}); got["ok"] != true {
			t.Fatalf("claim %s: %v", a.name, got)
		}
		if got := call(c, r, Request{Op: "session.attach", AgentID: a.id, Name: a.name, Workstream: a.workstream, Program: "other", SessionPID: pid, SessionStart: start}); got["ok"] != true {
			t.Fatalf("attach %s: %v", a.name, got)
		}
		c.Close()
	}
	subscribe := func(agentID string) (map[string]any, net.Conn) {
		t.Helper()
		c, r := open()
		if got := call(c, r, Request{Op: "session.subscribe", AgentID: agentID, SessionPID: pid}); got["ok"] != true {
			t.Fatalf("subscribe %q: %v", agentID, got)
		}
		return readLine(t, r), c
	}

	t.Run("listener gets the agent it names", func(t *testing.T) {
		for _, a := range agents {
			first, c := subscribe(a.id)
			c.Close()
			if first["type"] != "connect" || first["agentId"] != a.id {
				t.Fatalf("%s got %+v", a.name, first)
			}
		}
	})

	detach, dr := open()
	if got := call(detach, dr, Request{Op: "session.detach", AgentID: "agm_caches", SessionPID: pid, Reason: sup.ReasonLeftWorkstream}); got["ok"] != true {
		t.Fatalf("leave: %v", got)
	}
	detach.Close()

	t.Run("an agent that left is not restarted by a listener", func(t *testing.T) {
		first, c := subscribe("agm_caches")
		c.Close()
		if first["type"] != "detached" {
			t.Fatalf("got %+v, want detached", first)
		}
		d, _ := m.Attached("agm_caches")
		if d.State != "stopped" || d.Workstream != "" {
			t.Fatalf("caches-lead = %s in %q, want stopped with no workstream", d.State, d.Workstream)
		}
	})

	t.Run("a session-only request skips the agent that left", func(t *testing.T) {
		first, c := subscribe("")
		c.Close()
		if first["type"] != "connect" || first["agentId"] != "agm_traffic" {
			t.Fatalf("got %+v, want traffic-counters-lead", first)
		}
	})

	t.Run("an agent stopped locally is not restarted by a listener", func(t *testing.T) {
		if err := m.Stop(context.Background(), "traffic-counters-lead"); err != nil {
			t.Fatal(err)
		}
		first, c := subscribe("agm_traffic")
		c.Close()
		if first["type"] != "detached" {
			t.Fatalf("got %+v, want detached", first)
		}
	})
}

func readLine(t *testing.T, r *bufio.Reader) map[string]any {
	t.Helper()
	line, err := r.ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err = json.Unmarshal(line, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
