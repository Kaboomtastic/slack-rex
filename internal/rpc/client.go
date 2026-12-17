package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

// Client calls the local slack-rex daemon over its Unix domain socket.
type Client struct {
	socketPath string
	dialFunc   func(ctx context.Context) (net.Conn, error)
}

// NewClient creates a daemon RPC client.
func NewClient(socketPath string) *Client {
	return &Client{socketPath: socketPath}
}

func (c *Client) dial(ctx context.Context) (net.Conn, error) {
	if c.dialFunc != nil {
		return c.dialFunc(ctx)
	}
	dialer := net.Dialer{Timeout: 3 * time.Second}
	return dialer.DialContext(ctx, "unix", c.socketPath)
}

// Ping checks whether the daemon is reachable.
func (c *Client) Ping(ctx context.Context) bool {
	var status StatusResult
	return c.Call(ctx, "status", nil, &status) == nil
}

// Call invokes a single unary RPC method on the daemon.
func (c *Client) Call(ctx context.Context, method string, params any, dst any) error {
	conn, err := c.dial(ctx)
	if err != nil {
		return fmt.Errorf("connect slack-rex daemon (%s): %w (start it with `slack-rex daemon`)", c.socketPath, err)
	}
	defer conn.Close()

	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}

	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		rawParams = b
	}
	if err := json.NewEncoder(conn).Encode(Request{Method: method, Params: rawParams}); err != nil {
		return err
	}

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return err
		}
		return errors.New("daemon closed connection without response")
	}
	var resp Response
	if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
		return fmt.Errorf("decode rpc response: %w", err)
	}
	if !resp.OK {
		return errors.New(resp.Error)
	}
	if dst != nil && len(resp.Result) > 0 {
		if err := json.Unmarshal(resp.Result, dst); err != nil {
			return fmt.Errorf("decode rpc result: %w", err)
		}
	}
	return nil
}

// Subscribe opens a persistent event stream from the daemon until ctx is cancelled.
func (c *Client) Subscribe(ctx context.Context) (<-chan Event, error) {
	conn, err := c.dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("subscribe slack-rex daemon: %w", err)
	}
	if err := json.NewEncoder(conn).Encode(Request{Method: "subscribe"}); err != nil {
		_ = conn.Close()
		return nil, err
	}

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	if !scanner.Scan() {
		_ = conn.Close()
		return nil, errors.New("daemon did not acknowledge subscription")
	}
	var ack Response
	if err := json.Unmarshal(scanner.Bytes(), &ack); err != nil || !ack.OK {
		_ = conn.Close()
		return nil, fmt.Errorf("subscribe failed: %s", ack.Error)
	}

	ch := make(chan Event, 64)
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
	go func() {
		defer close(ch)
		defer conn.Close()
		for scanner.Scan() {
			var ev Event
			if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
				continue
			}
			select {
			case ch <- ev:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}
