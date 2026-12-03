package psi

import (
	"context"
	"math/rand"
	"time"

	"github.com/ekosaputra30/velomet-core/internal/contract"
)

// Sleeper is the injectable sleep seam used between retry attempts.
type Sleeper interface {
	Sleep(ctx context.Context, d time.Duration) error
}

// realSleeper is the production Sleeper; it aborts when the context ends.
type realSleeper struct{}

func (realSleeper) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// backoff computes capped exponential delays with injectable jitter.
type backoff struct {
	sleeper Sleeper
	rand    func() float64
}

func newBackoff(sleeper Sleeper, randFn func() float64) *backoff {
	if sleeper == nil {
		sleeper = realSleeper{}
	}
	if randFn == nil {
		randFn = rand.Float64
	}
	return &backoff{sleeper: sleeper, rand: randFn}
}

// delay returns min(MaxBackoff, BaseBackoff*2^attempt) scaled by
// jitter = 0.5 + rand()*0.5, yielding the range [0.5, 1.0) * base.
func (b *backoff) delay(attempt int) time.Duration {
	base := contract.PSIBaseBackoff
	for i := 0; i < attempt && base < contract.PSIMaxBackoff; i++ {
		base *= 2
	}
	if base > contract.PSIMaxBackoff {
		base = contract.PSIMaxBackoff
	}
	jitter := 0.5 + b.rand()*0.5
	delay := time.Duration(float64(base) * jitter)
	if delay >= base {
		delay = base - 1
	}
	return delay
}

// wait sleeps for the attempt delay, surfacing context cancellation.
func (b *backoff) wait(ctx context.Context, attempt int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return b.sleeper.Sleep(ctx, b.delay(attempt))
}
