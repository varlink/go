package varlink

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/varlink/go/varlink/internal/ctxio"
)

func TestNewConnection(t *testing.T) {
	// Start a simple TCP listener
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	addr := listener.Addr().String()

	// Test NewConnection
	conn, err := NewConnection(context.Background(), "tcp:"+addr)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

func TestNewConnectionWithDialer(t *testing.T) {
	// Start a simple TCP listener
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	addr := listener.Addr().String()

	// Track if custom dialer was called
	called := false
	customDialer := &testDialer{
		Dialer: &net.Dialer{},
		onDial: func() { called = true },
	}

	// Test NewConnectionWithDialer
	conn, err := NewConnectionWithDialer(context.Background(), "tcp:"+addr, customDialer)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if !called {
		t.Fatal("custom dialer was not used")
	}
}

// testDialer wraps net.Dialer to track usage
type testDialer struct {
	*net.Dialer
	onDial func()
}

func (d *testDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d.onDial()

	return d.Dialer.DialContext(ctx, network, address)
}

// callWithReply calls a method on a connection whose peer answers with the
// given raw reply, and returns the error of the call.
func callWithReply(t *testing.T, reply string) error {
	t.Helper()

	client, server := net.Pipe()
	defer client.Close()

	done := make(chan error, 1)
	go func() {
		defer server.Close()
		if _, err := ctxio.NewConn(server).ReadBytes(context.Background(), 0); err != nil {
			done <- err
			return
		}
		_, err := server.Write([]byte(reply + "\000"))
		done <- err
	}()

	c := &Connection{conn: ctxio.NewConn(client)}
	callErr := c.Call(context.Background(), "org.example.test.Ping", nil, nil)
	if err := <-done; err != nil {
		t.Fatalf("peer: %v", err)
	}
	return callErr
}

func TestDispatchErrorWithoutFields(t *testing.T) {
	// The targets are pointers, since DispatchError returns pointers.
	errs := []struct {
		name string
		as   func(error) bool
	}{
		{"org.varlink.service.PermissionDenied", func(err error) bool {
			var target *PermissionDenied
			return errors.As(err, &target)
		}},
		{"org.varlink.service.ExpectedMore", func(err error) bool {
			var target *ExpectedMore
			return errors.As(err, &target)
		}},
		{"org.varlink.service.ExpectedUpgrade", func(err error) bool {
			var target *ExpectedUpgrade
			return errors.As(err, &target)
		}},
	}
	shapes := []struct {
		name       string
		parameters string
	}{
		{"EmptyParameters", `"parameters":{},`},
		{"NullParameters", `"parameters":null,`},
		{"NoParameters", ``},
	}

	for _, e := range errs {
		for _, shape := range shapes {
			t.Run(e.name+"/"+shape.name, func(t *testing.T) {
				err := callWithReply(t, `{`+shape.parameters+`"error":"`+e.name+`"}`)
				if !e.as(err) {
					t.Fatalf("unexpected error type %T: %v", err, err)
				}
				expect(t, e.name, err.Error())
			})
		}
	}
}
