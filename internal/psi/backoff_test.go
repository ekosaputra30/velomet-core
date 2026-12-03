package psi

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

type recordingSleeper struct {
	delays []time.Duration
	err    error
}

func (r *recordingSleeper) Sleep(_ context.Context, d time.Duration) error {
	r.delays = append(r.delays, d)
	return r.err
}

func TestJitterLowerBound(t *testing.T) {
	sleeper := &recordingSleeper{}
	b := newBackoff(sleeper, func() float64 { return 0 })
	delay := b.delay(0)

	want := time.Duration(float64(contract.PSIBaseBackoff) * 0.5)
	if delay != want {
		t.Fatalf("expected lower-bound delay %v, got %v", want, delay)
	}
}

func TestJitterUpperBound(t *testing.T) {
	sleeper := &recordingSleeper{}
	b := newBackoff(sleeper, func() float64 { return math.Nextafter(1, 0) })
	delay := b.delay(0)

	if delay >= contract.PSIBaseBackoff {
		t.Fatalf("expected upper-bound delay < %v, got %v", contract.PSIBaseBackoff, delay)
	}
	if delay <= contract.PSIBaseBackoff/2 {
		t.Fatalf("expected upper-bound delay > %v, got %v", contract.PSIBaseBackoff/2, delay)
	}
}

func TestDelayGrowsAndCaps(t *testing.T) {
	sleeper := &recordingSleeper{}
	b := newBackoff(sleeper, func() float64 { return 0 })

	if got, want := b.delay(0), contract.PSIBaseBackoff/2; got != want {
		t.Fatalf("attempt 0: expected %v, got %v", want, got)
	}
	if got, want := b.delay(1), contract.PSIBaseBackoff; got != want {
		t.Fatalf("attempt 1: expected %v, got %v", want, got)
	}
	if got := b.delay(10); got != contract.PSIMaxBackoff/2 {
		t.Fatalf("attempt 10: expected capped %v, got %v", contract.PSIMaxBackoff/2, got)
	}
}

func TestSleepHonorsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := (realSleeper{}).Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestContextCancelDuringSleep(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	sleeper := &cancelingSleeper{cancel: cancel}

	b := newBackoff(sleeper, func() float64 { return 0 })
	if err := b.wait(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from wait, got %v", err)
	}
	if !sleeper.called {
		t.Fatal("expected sleeper to be invoked before cancellation surfaced")
	}
}

func TestWaitReturnsEarlyOnCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sleeper := &recordingSleeper{}

	if err := newBackoff(sleeper, nil).wait(ctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if len(sleeper.delays) != 0 {
		t.Fatalf("expected no sleep on pre-canceled context, got %v", sleeper.delays)
	}
}

func TestNewBackoffDefaults(t *testing.T) {
	b := newBackoff(nil, nil)
	if b.sleeper == nil || b.rand == nil {
		t.Fatal("expected default sleeper and rand seams")
	}
	if delay := b.delay(0); delay < contract.PSIBaseBackoff/2 || delay >= contract.PSIBaseBackoff {
		t.Fatalf("default jitter delay out of range: %v", delay)
	}
}

type cancelingSleeper struct {
	cancel func()
	called bool
}

func (c *cancelingSleeper) Sleep(ctx context.Context, _ time.Duration) error {
	c.called = true
	c.cancel()
	return ctx.Err()
}
