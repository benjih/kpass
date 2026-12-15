package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/benjih/kpass/internal/agent"
	"github.com/benjih/kpass/internal/keepass"
)

func frames(t *testing.T, msgs ...any) io.Reader {
	t.Helper()
	var buf bytes.Buffer
	for _, m := range msgs {
		if err := writeNativeMessage(&buf, m); err != nil {
			t.Fatal(err)
		}
	}
	return &buf
}

func readReplies(t *testing.T, r io.Reader) []nativeReply {
	t.Helper()
	var out []nativeReply
	for {
		b, err := readNativeMessage(r)
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		var rep nativeReply
		if err := json.Unmarshal(b, &rep); err != nil {
			t.Fatalf("bad reply %q: %v", b, err)
		}
		out = append(out, rep)
	}
}

type scriptedAgent struct {
	requests []agent.Request
	reply    func(agent.Request) agent.Response
	failNext bool
}

func (s *scriptedAgent) Do(r agent.Request) (agent.Response, error) {
	if s.failNext {
		s.failNext = false
		return agent.Response{}, errors.New("broken pipe")
	}
	s.requests = append(s.requests, r)
	return s.reply(r), nil
}
func (s *scriptedAgent) Close() error { return nil }

func TestNativeHostInvocationDetected(t *testing.T) {
	if !isNativeHostInvocation([]string{"chrome-extension://abc/"}) {
		t.Error("chrome invocation not detected")
	}
	if isNativeHostInvocation([]string{"read"}) || isNativeHostInvocation(nil) {
		t.Error("false positive")
	}
}

func TestNativeHostFlow(t *testing.T) {
	sa := &scriptedAgent{reply: func(r agent.Request) agent.Response {
		switch r.Op {
		case agent.OpStatus:
			return agent.Response{OK: true, Unlocked: true}
		case agent.OpLogins:
			return agent.Response{OK: true, Logins: []keepass.Login{{UUID: "gh", Title: "GitHub", Username: "octo"}}}
		case agent.OpFill:
			if r.UUID != "gh" {
				return agent.Response{Code: agent.CodeNoMatch, Error: "no"}
			}
			return agent.Response{OK: true, Logins: []keepass.Login{{UUID: "gh", Username: "octo", Password: "pw"}}}
		case agent.OpShow:
			return agent.Response{OK: true}
		}
		return agent.Response{Code: agent.CodeBadRequest}
	}}
	var out bytes.Buffer
	h := newHarness("", "", "")
	h.env.Stdin = frames(t,
		nativeMessage{ID: 1, Type: "status"},
		nativeMessage{ID: 2, Type: "logins", URL: "https://github.com/login"},
		nativeMessage{ID: 3, Type: "fill", URL: "https://github.com/login", UUID: "gh"},
		nativeMessage{ID: 4, Type: "fill", URL: "https://github.com/login", UUID: "bank"},
		nativeMessage{ID: 5, Type: "open", URL: "https://github.com/login"},
		nativeMessage{ID: 6, Type: "bogus"},
	)
	h.env.Stdout = &out
	h.env.Agent = func() (AgentConn, error) { return sa, nil }

	if code := Main([]string{"chrome-extension://" + "x" + "/"}, h.env); code != 0 {
		t.Fatalf("exit %d: %s", code, h.stderr)
	}
	r := readReplies(t, &out)
	if len(r) != 6 {
		t.Fatalf("got %d replies: %+v", len(r), r)
	}
	for i, rep := range r {
		if rep.ID != i+1 {
			t.Errorf("reply %d has id %d", i, rep.ID)
		}
	}
	if !r[0].OK || !r[0].Running || !r[0].Unlocked {
		t.Errorf("status = %+v", r[0])
	}
	if !r[1].OK || len(r[1].Logins) != 1 || r[1].Logins[0].Password != "" {
		t.Errorf("logins = %+v", r[1])
	}
	if !r[2].OK || r[2].Username != "octo" || r[2].Password != "pw" {
		t.Errorf("fill = %+v", r[2])
	}
	if r[3].OK || r[3].Code != agent.CodeNoMatch || r[3].Password != "" {
		t.Errorf("mismatched fill = %+v", r[3])
	}
	if !r[4].OK || !r[4].Running {
		t.Errorf("open = %+v", r[4])
	}
	if r[5].OK || r[5].Code != agent.CodeBadRequest {
		t.Errorf("bogus = %+v", r[5])
	}
	if h.stderr.Len() != 0 {
		t.Errorf("stderr = %q", h.stderr)
	}
}

func TestNativeHostNotRunningOpensDeepLink(t *testing.T) {
	var opened []string
	var out bytes.Buffer
	h := newHarness("", "", "")
	h.env.Stdin = frames(t,
		nativeMessage{ID: 1, Type: "status"},
		nativeMessage{ID: 2, Type: "logins", URL: "https://github.com/"},
		nativeMessage{ID: 3, Type: "open", URL: "https://login.github.com/x?y=1"},
	)
	h.env.Stdout = &out
	h.env.Agent = func() (AgentConn, error) { return nil, agent.ErrNotRunning }
	h.env.Open = func(u string) error { opened = append(opened, u); return nil }

	Main([]string{"native-host"}, h.env)
	r := readReplies(t, &out)
	if !r[0].OK || r[0].Running {
		t.Errorf("status = %+v", r[0])
	}
	if r[1].OK || r[1].Code != codeNotRunning {
		t.Errorf("logins = %+v", r[1])
	}
	if !r[2].OK || len(opened) != 1 || opened[0] != "kpass://fill?host=login.github.com" {
		t.Errorf("open = %+v, opened %v", r[2], opened)
	}
}

func TestNativeHostReconnects(t *testing.T) {
	sa := &scriptedAgent{reply: func(agent.Request) agent.Response { return agent.Response{OK: true, Unlocked: true} }}
	dials := 0
	var out bytes.Buffer
	h := newHarness("", "", "")
	h.env.Stdin = frames(t, nativeMessage{ID: 1, Type: "status"}, nativeMessage{ID: 2, Type: "status"})
	h.env.Stdout = &out
	h.env.Agent = func() (AgentConn, error) { dials++; return sa, nil }

	// First request works; the connection then breaks before the second.
	origReply := sa.reply
	sa.reply = func(r agent.Request) agent.Response { sa.failNext = true; sa.reply = origReply; return origReply(r) }
	Main([]string{"native-host"}, h.env)
	r := readReplies(t, &out)
	if len(r) != 2 || !r[1].Running || dials != 2 {
		t.Errorf("replies %+v, dials %d", r, dials)
	}
}

func TestNativeMessageLimits(t *testing.T) {
	var buf bytes.Buffer
	binary.Write(&buf, binary.NativeEndian, uint32(maxNativeMessage+1))
	if _, err := readNativeMessage(&buf); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("err = %v", err)
	}
	// Malformed JSON gets an error reply rather than killing the host.
	var in, out bytes.Buffer
	binary.Write(&in, binary.NativeEndian, uint32(3))
	in.WriteString("{x}")
	h := newHarness("", "", "")
	h.env.Stdin, h.env.Stdout = &in, &out
	Main([]string{"native-host"}, h.env)
	if r := readReplies(t, &out); len(r) != 1 || r[0].Code != agent.CodeBadRequest {
		t.Errorf("replies = %+v", r)
	}
}

func TestNativeHostNoMatchingLogins(t *testing.T) {
	sa := &scriptedAgent{reply: func(agent.Request) agent.Response { return agent.Response{OK: true} }}
	var out bytes.Buffer
	h := newHarness("", "", "")
	h.env.Stdin = frames(t, nativeMessage{ID: 1, Type: "logins", URL: "https://no-entry.example/"})
	h.env.Stdout = &out
	h.env.Agent = func() (AgentConn, error) { return sa, nil }
	Main([]string{"native-host"}, h.env)
	r := readReplies(t, &out)
	// The extension must treat a missing "logins" key as "no logins".
	if len(r) != 1 || !r[0].OK || len(r[0].Logins) != 0 {
		t.Errorf("replies = %+v", r)
	}
}
