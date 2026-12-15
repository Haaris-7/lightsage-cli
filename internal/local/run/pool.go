package run

import (
	"context"
	"sync"
)

// Pool runs worker over items with at most limit at a time. Results keep the items' order; items that
// never started because ctx was cancelled are left out. The first error stops new items and is
// returned once the running ones finish.
func Pool[T, R any](ctx context.Context, items []T, limit int, worker func(item T, index int) (R, error)) ([]R, error) {
	type done struct {
		ok    bool
		value R
	}
	results := make([]done, len(items))
	var (
		mu      sync.Mutex
		next    int
		failure error
		wg      sync.WaitGroup
	)
	take := func() (int, bool) {
		mu.Lock()
		defer mu.Unlock()
		if next >= len(items) || failure != nil || ctx.Err() != nil {
			return 0, false
		}
		next++
		return next - 1, true
	}
	lanes := max(1, min(limit, len(items)))
	for range lanes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i, ok := take()
				if !ok {
					return
				}
				v, err := worker(items[i], i)
				mu.Lock()
				if err != nil {
					if failure == nil {
						failure = err
					}
				} else {
					results[i] = done{ok: true, value: v}
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if failure != nil {
		return nil, failure
	}
	out := []R{}
	for _, r := range results {
		if r.ok {
			out = append(out, r.value)
		}
	}
	return out, nil
}
