package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// drainTransport is a transport whose connection answers every request it
// read before it reports the end of its input. The SDK closes a connection
// as soon as a read fails, which drops the answers still running: a client
// that writes its requests and closes the server's stdin would get none.
type drainTransport struct{ sdk.Transport }

func (t drainTransport) Connect(ctx context.Context) (sdk.Connection, error) {
	c, err := t.Transport.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &drainConn{Connection: c, idle: make(chan struct{}, 1), pending: map[string]bool{}}, nil
}

type drainConn struct {
	sdk.Connection

	mu      sync.Mutex
	pending map[string]bool // the requests read and not answered yet
	idle    chan struct{}   // signaled when pending becomes empty
}

func (c *drainConn) Read(ctx context.Context) (jsonrpc.Message, error) {
	msg, err := c.Connection.Read(ctx)
	if err != nil {
		c.wait(ctx)
		return nil, err
	}
	if req, ok := msg.(*jsonrpc.Request); ok {
		switch {
		case req.ID.IsValid():
			c.mu.Lock()
			c.pending[idKey(req.ID.Raw())] = true
			c.mu.Unlock()
		case req.Method == "notifications/cancelled":
			// A cancelled request gets no answer.
			c.done(cancelledID(req.Params))
		}
	}
	return msg, nil
}

func (c *drainConn) Write(ctx context.Context, msg jsonrpc.Message) error {
	err := c.Connection.Write(ctx, msg)
	if resp, ok := msg.(*jsonrpc.Response); ok && resp.ID.IsValid() {
		c.done(idKey(resp.ID.Raw()))
	}
	return err
}

// done forgets the request whose key is key.
func (c *drainConn) done(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.pending[key] {
		return
	}
	delete(c.pending, key)
	if len(c.pending) == 0 {
		select {
		case c.idle <- struct{}{}:
		default:
		}
	}
}

// wait returns once every request read is answered, or ctx is done.
func (c *drainConn) wait(ctx context.Context) {
	for {
		c.mu.Lock()
		n := len(c.pending)
		c.mu.Unlock()
		if n == 0 {
			return
		}
		select {
		case <-c.idle:
		case <-ctx.Done():
			return
		}
	}
}

// idKey is the key of a request's id: a number or a string.
func idKey(v any) string {
	switch v := v.(type) {
	case json.Number:
		return "n" + v.String()
	case float64:
		return fmt.Sprintf("n%v", int64(v))
	case string:
		return "s" + v
	default:
		return fmt.Sprintf("n%v", v)
	}
}

// cancelledID is the key of the request that a notifications/cancelled
// names, "" when it names none.
func cancelledID(params json.RawMessage) string {
	var p struct {
		RequestID any `json:"requestId"`
	}
	dec := json.NewDecoder(bytes.NewReader(params))
	dec.UseNumber()
	if dec.Decode(&p) != nil || p.RequestID == nil {
		return ""
	}
	return idKey(p.RequestID)
}

// nopWriteCloser is a writer whose Close does nothing: the server never
// closes the stdout it was given.
type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
