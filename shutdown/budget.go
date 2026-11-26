// Package shutdown carries a supervisor's cooperative write deadline.
package shutdown

import (
	"context"
	"time"
)

type key struct{}

type Budget struct {
	ready    chan struct{}
	deadline time.Time
}

func WithBudget(ctx context.Context) (context.Context, *Budget) {
	b := &Budget{ready: make(chan struct{})}
	return context.WithValue(ctx, key{}, b), b
}

func FromContext(ctx context.Context) *Budget {
	b, _ := ctx.Value(key{}).(*Budget)
	return b
}

// Start is called once by the supervisor, before publishing link cancellation.
func (b *Budget) Start(deadline time.Time) {
	b.deadline = deadline
	close(b.ready)
}

func (b *Budget) Ready() <-chan struct{} { return b.ready }

// Deadline is read only after Ready has closed.
func (b *Budget) Deadline() time.Time { return b.deadline }
