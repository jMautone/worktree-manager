package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"sync"
)

// request is a JSON-RPC request or notification: a notification has no id.
type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// response is a JSON-RPC response: a result or an error.
type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

var nullID = json.RawMessage("null")

// conn is one run of the server over in and out: the handshake's state,
// the calls in flight, and the writer of responses.
type conn struct {
	s   *Server
	out io.Writer

	writeMu  sync.Mutex
	writeErr error

	mu          sync.Mutex
	initialized bool
	inflight    map[string]*call // by idKey
	wg          sync.WaitGroup
}

// call is a request in flight.
type call struct {
	cancel    context.CancelFunc
	cancelled bool
}

// Run serves s over in and out, one JSON-RPC message per line, until in
// ends and every request read is answered, or ctx is done. Neither in nor
// out is closed.
func Run(ctx context.Context, s *Server, in io.Reader, out io.Writer) error {
	c := &conn{s: s, out: out, inflight: map[string]*call{}}
	r := bufio.NewReader(in)
	for {
		line, err := r.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			c.handle(ctx, line)
		}
		if err != nil {
			c.wg.Wait()
			if err == io.EOF {
				err = nil
			}
			if err == nil {
				c.writeMu.Lock()
				err = c.writeErr
				c.writeMu.Unlock()
			}
			return err
		}
		if ctx.Err() != nil {
			c.wg.Wait()
			return nil
		}
	}
}

// handle reads one line. Notifications and initialize run here, in order;
// any other call runs in a goroutine of its own.
func (c *conn) handle(ctx context.Context, line []byte) {
	if line[0] == '[' {
		c.write(response{ID: nullID, Error: &rpcError{Code: codeInvalidRequest, Message: "batches are not supported"}})
		return
	}
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		c.write(response{ID: nullID, Error: &rpcError{Code: codeParseError, Message: "parse error: " + err.Error()}})
		return
	}
	isCall := len(req.ID) > 0 && string(req.ID) != "null"
	if req.JSONRPC != "2.0" || req.Method == "" {
		if isCall {
			c.write(response{ID: req.ID, Error: &rpcError{Code: codeInvalidRequest, Message: "not a JSON-RPC 2.0 request"}})
		}
		return
	}
	if !isCall {
		c.notify(req)
		return
	}
	modern, rerr := classify(req.Params)
	if rerr != nil {
		c.write(response{ID: req.ID, Error: rerr})
		return
	}
	if !modern {
		c.mu.Lock()
		initialized := c.initialized
		c.mu.Unlock()
		switch {
		case req.Method == "initialize":
			res, err := c.s.initialize(req.Params)
			if err == nil {
				c.mu.Lock()
				c.initialized = true
				c.mu.Unlock()
			}
			c.reply(req.ID, res, err)
			return
		case !initialized && req.Method != "ping":
			c.write(response{ID: req.ID, Error: &rpcError{Code: codeInvalidRequest, Message: "method " + req.Method + " is invalid before initialize"}})
			return
		}
	}

	key := idKey(req.ID)
	cctx, cancel := context.WithCancel(ctx)
	cl := &call{cancel: cancel}
	c.mu.Lock()
	c.inflight[key] = cl
	c.mu.Unlock()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer cancel()
		res, err := c.s.dispatch(cctx, req, modern)
		c.mu.Lock()
		delete(c.inflight, key)
		cancelled := cl.cancelled
		c.mu.Unlock()
		if !cancelled {
			c.reply(req.ID, res, err)
		}
	}()
}

// notify handles a notification: only cancellation does anything.
func (c *conn) notify(req request) {
	if req.Method != "notifications/cancelled" {
		return
	}
	var p struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if json.Unmarshal(req.Params, &p) != nil || len(p.RequestID) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if cl, ok := c.inflight[idKey(p.RequestID)]; ok {
		cl.cancelled = true
		cl.cancel()
	}
}

// reply writes the response to the request id: res, or err.
func (c *conn) reply(id json.RawMessage, res map[string]any, err *rpcError) {
	if err != nil {
		c.write(response{ID: id, Error: err})
		return
	}
	c.write(response{ID: id, Result: res})
}

// write writes one message and its line break, one message at a time.
func (c *conn) write(r response) {
	r.JSONRPC = "2.0"
	data, err := json.Marshal(r)
	if err != nil {
		data, _ = json.Marshal(response{JSONRPC: "2.0", ID: r.ID, Error: &rpcError{Code: codeInternalError, Message: "cannot encode the result: " + err.Error()}})
	}
	data = append(data, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.writeErr != nil {
		return
	}
	_, c.writeErr = c.out.Write(data)
}

// idKey is the key of a request id: its JSON, compacted, so that 7 and 7.0
// stay apart but spacing does not matter.
func idKey(id json.RawMessage) string {
	var b bytes.Buffer
	if json.Compact(&b, id) != nil {
		return string(id)
	}
	return b.String()
}
