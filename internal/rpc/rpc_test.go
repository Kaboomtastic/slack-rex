package rpc

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"
)

func TestServerClientAndSubscribe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := NewServer("in-memory", func(ctx context.Context, method string, params json.RawMessage) (any, error) {
		if method == "ping_test" {
			return map[string]string{"pong": "ok"}, nil
		}
		return nil, nil
	})

	cl := &Client{
		socketPath: "in-memory",
		dialFunc: func(ctx context.Context) (net.Conn, error) {
			c1, c2 := net.Pipe()
			go srv.ServeConn(ctx, c2)
			return c1, nil
		},
	}

	var out map[string]string
	if err := cl.Call(ctx, "ping_test", nil, &out); err != nil {
		t.Fatalf("Call: %v", err)
	}
	if out["pong"] != "ok" {
		t.Fatalf("unexpected reply: %+v", out)
	}

	sub, err := cl.Subscribe(ctx)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	srv.Broadcast(Event{Type: "inbox_changed", TeamID: "T1", ChannelID: "D1"})

	select {
	case ev := <-sub:
		if ev.Type != "inbox_changed" || ev.ChannelID != "D1" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for subscribed event")
	}
}
