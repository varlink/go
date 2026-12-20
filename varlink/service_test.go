package varlink_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/varlink/go/varlink"
)

func newTestService(t *testing.T) *varlink.Service {
	t.Helper()
	svc, err := varlink.NewService("Varlink", "Test", "1", "https://github.com/varlink/go")
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc
}

// TestShutdownDuringListen checks that Listen returns nil when Shutdown runs
// as soon as the listener exists, before the accept loop starts.
func TestShutdownDuringListen(t *testing.T) {
	for i := 0; i < 200; i++ {
		svc := newTestService(t)
		errc := make(chan error, 1)
		go func() {
			errc <- svc.Listen(context.Background(), "tcp:127.0.0.1:0", 0)
		}()

		for deadline := time.Now().Add(10 * time.Second); ; {
			l, err := svc.GetListener()
			if err != nil {
				t.Fatalf("GetListener: %v", err)
			}
			if l != nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("Listen did not create a listener")
			}
		}
		if err := svc.Shutdown(); err != nil {
			t.Fatalf("Shutdown: %v", err)
		}

		select {
		case err := <-errc:
			if err != nil {
				t.Fatalf("Listen: %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("Listen did not return after Shutdown")
		}
	}
}

// TestShutdownBeforeDoListen checks that DoListen returns nil when Shutdown
// already closed the listener, with and without a timeout to refresh.
func TestShutdownBeforeDoListen(t *testing.T) {
	for _, timeout := range []time.Duration{0, 10 * time.Second} {
		t.Run(fmt.Sprintf("timeout=%v", timeout), func(t *testing.T) {
			ctx := context.Background()
			svc := newTestService(t)
			if err := svc.Bind(ctx, "tcp:127.0.0.1:0"); err != nil {
				t.Fatalf("Bind: %v", err)
			}
			if err := svc.Shutdown(); err != nil {
				t.Fatalf("Shutdown: %v", err)
			}
			if err := svc.DoListen(ctx, timeout); err != nil {
				t.Errorf("DoListen: %v", err)
			}
		})
	}
}

// TestListenerClosedWithoutShutdown checks that DoListen reports a listener
// that something other than Shutdown closed, also when Shutdown stopped the
// service before it was bound again.
func TestListenerClosedWithoutShutdown(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)
	if err := svc.Bind(ctx, "tcp:127.0.0.1:0"); err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if err := svc.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	if err := svc.Bind(ctx, "tcp:127.0.0.1:0"); err != nil {
		t.Fatalf("second Bind: %v", err)
	}
	l, err := svc.GetListener()
	if err != nil {
		t.Fatalf("GetListener: %v", err)
	}
	l.Close()
	if err := svc.DoListen(ctx, 0); err == nil {
		t.Error("DoListen returned nil for a listener Shutdown did not close")
	}
}
