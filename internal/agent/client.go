package agent

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

// Client talks to a running KPass app.
type Client struct {
	conn net.Conn
	rd   *bufio.Reader
}

// ErrNotRunning means no KPass app is listening.
var ErrNotRunning = errors.New("KPass is not running")

// Dial connects to the first reachable agent socket.
func Dial() (*Client, error) {
	for _, p := range ClientSocketPaths() {
		if c, err := DialPath(p); err == nil {
			return c, nil
		}
	}
	return nil, ErrNotRunning
}

// DialPath connects to the agent socket at path.
func DialPath(path string) (*Client, error) {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, rd: bufio.NewReader(conn)}, nil
}

// Close closes the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Do sends req and waits for the response. Requests that need approval can
// block until the user answers in the app.
func (c *Client) Do(req Request) (Response, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return Response{}, err
	}
	if _, err := c.conn.Write(append(b, '\n')); err != nil {
		return Response{}, err
	}
	line, err := c.rd.ReadBytes('\n')
	if err != nil {
		return Response{}, fmt.Errorf("reading agent response: %w", err)
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		return Response{}, fmt.Errorf("decoding agent response: %w", err)
	}
	return resp, nil
}

// Error is a failed Response as a Go error.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// Err returns nil for a successful response, otherwise an *Error.
func (r Response) Err() error {
	if r.OK {
		return nil
	}
	msg := r.Error
	if msg == "" {
		msg = "agent request failed"
	}
	return &Error{Code: r.Code, Message: msg}
}

// IsCode reports whether err is an agent *Error with the given code.
func IsCode(err error, code string) bool {
	var ae *Error
	return errors.As(err, &ae) && ae.Code == code
}
