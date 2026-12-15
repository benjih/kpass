package cli

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/benjih/kpass/internal/agent"
	"github.com/benjih/kpass/internal/keepass"
)

// NativeHostName is the native messaging host name the browser extension
// connects to (chrome.runtime.sendNativeMessage("com.benjih.kpass", ...)).
const NativeHostName = "com.benjih.kpass"

// isNativeHostInvocation reports whether the browser launched us as a native
// messaging host. Chrome passes the calling extension's origin as the first
// argument; there is no subcommand.
func isNativeHostInvocation(args []string) bool {
	return len(args) > 0 && strings.HasPrefix(args[0], "chrome-extension://")
}

// nativeMessage is a request from the extension's background script. The URL
// is the page (frame) the extension wants to fill, as reported by the browser,
// not by the page itself.
type nativeMessage struct {
	ID   int    `json:"id"`
	Type string `json:"type"` // status, logins, fill, open
	URL  string `json:"url,omitempty"`
	UUID string `json:"uuid,omitempty"`
}

type nativeReply struct {
	ID       int             `json:"id"`
	OK       bool            `json:"ok"`
	Code     string          `json:"code,omitempty"`
	Error    string          `json:"error,omitempty"`
	Running  bool            `json:"running,omitempty"`
	Unlocked bool            `json:"unlocked,omitempty"`
	Logins   []keepass.Login `json:"logins,omitempty"`
	Username string          `json:"username,omitempty"`
	Password string          `json:"password,omitempty"`
}

// codeNotRunning is reported when the KPass app isn't running.
const codeNotRunning = "not_running"

// Native messaging frames are a 32-bit native-endian length then JSON.
// Browser→host messages are bounded generously; ours are tiny.
const maxNativeMessage = 1 << 20

func readNativeMessage(r io.Reader) ([]byte, error) {
	var n uint32
	if err := binary.Read(r, binary.NativeEndian, &n); err != nil {
		return nil, err
	}
	if n > maxNativeMessage {
		return nil, fmt.Errorf("native message too large (%d bytes)", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func writeNativeMessage(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := binary.Write(w, binary.NativeEndian, uint32(len(b))); err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// cmdNativeHost serves native messages on stdin/stdout until the browser
// closes stdin. Nothing else may be written to stdout.
func cmdNativeHost(env Env) error {
	h := &nativeHost{env: env}
	defer h.close()
	for {
		msg, err := readNativeMessage(env.Stdin)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var req nativeMessage
		var reply nativeReply
		if err := json.Unmarshal(msg, &req); err != nil {
			reply = nativeReply{Code: agent.CodeBadRequest, Error: "malformed message"}
		} else {
			reply = h.handle(req)
		}
		reply.ID = req.ID
		if err := writeNativeMessage(env.Stdout, reply); err != nil {
			return err
		}
	}
}

type nativeHost struct {
	env  Env
	conn AgentConn
}

func (h *nativeHost) close() {
	if h.conn != nil {
		h.conn.Close()
	}
}

// agentDo sends req to the app, reconnecting once if the connection dropped
// (e.g. KPass was restarted while the browser kept us alive).
func (h *nativeHost) agentDo(req agent.Request) (agent.Response, error) {
	for attempt := 0; attempt < 2; attempt++ {
		if h.conn == nil {
			if h.env.Agent == nil {
				return agent.Response{}, agent.ErrNotRunning
			}
			c, err := h.env.Agent()
			if err != nil {
				return agent.Response{}, agent.ErrNotRunning
			}
			h.conn = c
		}
		resp, err := h.conn.Do(req)
		if err == nil {
			return resp, nil
		}
		h.conn.Close()
		h.conn = nil
	}
	return agent.Response{}, agent.ErrNotRunning
}

func notRunning() nativeReply {
	return nativeReply{Code: codeNotRunning, Error: "KPass is not running"}
}

func fromAgent(resp agent.Response) nativeReply {
	return nativeReply{OK: resp.OK, Code: resp.Code, Error: resp.Error}
}

func (h *nativeHost) handle(req nativeMessage) nativeReply {
	switch req.Type {
	case "status":
		resp, err := h.agentDo(agent.Request{Op: agent.OpStatus})
		if err != nil {
			return nativeReply{OK: true, Running: false}
		}
		return nativeReply{OK: true, Running: true, Unlocked: resp.Unlocked}

	case "logins":
		resp, err := h.agentDo(agent.Request{Op: agent.OpLogins, URL: req.URL})
		if err != nil {
			return notRunning()
		}
		reply := fromAgent(resp)
		reply.Running = true
		reply.Logins = resp.Logins
		if reply.OK && reply.Logins == nil {
			reply.Logins = []keepass.Login{}
		}
		return reply

	case "fill":
		resp, err := h.agentDo(agent.Request{Op: agent.OpFill, URL: req.URL, UUID: req.UUID})
		if err != nil {
			return notRunning()
		}
		reply := fromAgent(resp)
		reply.Running = true
		if resp.OK && len(resp.Logins) == 1 {
			reply.Username = resp.Logins[0].Username
			reply.Password = resp.Logins[0].Password
		}
		return reply

	case "open":
		// Bring KPass forward (to unlock it), filtered to the page's site.
		if _, err := h.agentDo(agent.Request{Op: agent.OpShow, URL: req.URL}); err == nil {
			return nativeReply{OK: true, Running: true}
		}
		link := "kpass://fill"
		if u, err := keepass.PageOrigin(req.URL); err == nil {
			link += "?host=" + url.QueryEscape(u.Hostname())
		}
		if h.env.Open == nil {
			return notRunning()
		}
		if err := h.env.Open(link); err != nil {
			return nativeReply{Code: agent.CodeError, Error: "could not start KPass: " + err.Error()}
		}
		return nativeReply{OK: true}

	default:
		return nativeReply{Code: agent.CodeBadRequest, Error: fmt.Sprintf("unknown message type %q", req.Type)}
	}
}
