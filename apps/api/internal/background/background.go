// Package background runs the loops a command has beside its server.
package background

import (
	"context"
	"sync"
)

// Start starts each run and returns a function that ends their context and
// waits for them.
func Start(runs ...func(context.Context)) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for _, run := range runs {
		wg.Go(func() { run(ctx) })
	}
	return func() {
		cancel()
		wg.Wait()
	}
}
