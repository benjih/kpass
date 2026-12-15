package bridge

/*
#include <stdlib.h>

void kpassRequestApproval(int id, const char *json);
void kpassCancelApproval(int id);
void kpassRequestShow(const char *host);
*/
import "C"

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/benjih/kpass/internal/agent"
	"github.com/benjih/kpass/internal/keepass"
)

// agentServer serves the CLI and browser extension; nil if it failed to start.
var agentServer *agent.Server

// StartAgent starts serving the agent socket. Call after NewDatabaseManager,
// which provides the object approval prompts are delivered through.
func StartAgent() {
	s := &agent.Server{Vault: agentVault{}, UI: agentUI{}}
	if err := s.Listen(agent.ServerSocketPath()); err != nil {
		fmt.Fprintln(os.Stderr, "kpass: agent:", err)
		return
	}
	agentServer = s
	go s.Serve()
}

// StopAgent closes the agent socket.
func StopAgent() {
	if agentServer != nil {
		agentServer.Close()
	}
}

// forgetAgentApprovals drops "don't ask again" decisions; called whenever
// the database is closed.
func forgetAgentApprovals() {
	if agentServer != nil {
		agentServer.Forget()
	}
}

// agentVault exposes the GUI's open database to the agent server, under the
// same mutex as every QML call.
type agentVault struct{}

func (agentVault) Status() (bool, string) {
	mu.Lock()
	defer mu.Unlock()
	return manager.IsOpen(), manager.FilePath()
}

func (agentVault) Resolve(refs []keepass.Ref) ([]string, error) {
	mu.Lock()
	defer mu.Unlock()
	values := make([]string, len(refs))
	for i, r := range refs {
		v, err := manager.Resolve(r)
		if err != nil {
			return nil, err
		}
		values[i] = v
	}
	return values, nil
}

func (agentVault) Logins(page string) ([]keepass.Login, error) {
	u, err := keepass.PageOrigin(page)
	if err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	return manager.Logins(u)
}

func (agentVault) Credential(page, uuid string) (keepass.Login, error) {
	u, err := keepass.PageOrigin(page)
	if err != nil {
		return keepass.Login{}, err
	}
	mu.Lock()
	defer mu.Unlock()
	return manager.Credential(u, uuid)
}

type approvalResult struct{ allow, remember bool }

var approvals struct {
	sync.Mutex
	next    int
	pending map[int]chan approvalResult
}

// agentUI asks QML for approval. Requests arrive on agent goroutines; the C++
// side queues the signal onto the Qt thread.
type agentUI struct{}

func (agentUI) Approve(ctx context.Context, p agent.Prompt) (bool, bool) {
	ch := make(chan approvalResult, 1)
	approvals.Lock()
	approvals.next++
	id := approvals.next
	if approvals.pending == nil {
		approvals.pending = map[int]chan approvalResult{}
	}
	approvals.pending[id] = ch
	approvals.Unlock()

	payload, err := json.Marshal(map[string]any{
		"title":         p.Title,
		"lines":         p.Lines,
		"rememberLabel": p.RememberLabel,
	})
	if err != nil {
		takeApproval(id)
		return false, false
	}
	cs := C.CString(string(payload))
	C.kpassRequestApproval(C.int(id), cs)
	C.free(unsafe.Pointer(cs))

	select {
	case r := <-ch:
		return r.allow, r.remember
	case <-ctx.Done():
		if takeApproval(id) != nil {
			C.kpassCancelApproval(C.int(id))
		}
		return false, false
	}
}

func (agentUI) Show(host string) {
	cs := C.CString(host)
	C.kpassRequestShow(cs)
	C.free(unsafe.Pointer(cs))
}

func takeApproval(id int) chan approvalResult {
	approvals.Lock()
	defer approvals.Unlock()
	ch := approvals.pending[id]
	delete(approvals.pending, id)
	return ch
}

// goRespondApproval delivers the user's answer to approval request id.
// Unknown or already-answered ids (e.g. timed out) are ignored.
//
//export goRespondApproval
func goRespondApproval(id, allow, remember C.int) {
	if ch := takeApproval(int(id)); ch != nil {
		ch <- approvalResult{allow: allow != 0, remember: remember != 0}
	}
}
