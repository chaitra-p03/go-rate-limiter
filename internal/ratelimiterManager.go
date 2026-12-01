package internal

import (
	"fmt"
	"log"
	"sync/atomic"
	"time"
	"context"
)

type RatelimiterManager struct {
	store Store

	totalRequests   int64
	allowedRequests int64
	deniedRequests  int64
}

func NewratelimiterManager() *RatelimiterManager {
	return NewRatelimiterManagerWithStore(NewMemoryStore())
}

func NewRatelimiterManagerWithStore(store Store) *RatelimiterManager {
	return &RatelimiterManager{
		store: store,
	}
}

func (rl *RatelimiterManager) AllowContext(
	ctx context.Context,
	identifier string,
	capacity, refillRate float64,
) (bool, float64, error) {
	allowed, remaining, err := rl.store.Allow(
		ctx,
		identifier,
		capacity,
		refillRate,
	)
	if err != nil {
		return false, 0, err
	}

	atomic.AddInt64(&rl.totalRequests, 1)
	if allowed {
		atomic.AddInt64(&rl.allowedRequests, 1)
	} else {
		atomic.AddInt64(&rl.deniedRequests, 1)
	}

	return allowed, remaining, nil
}

// temporarily for existing callers that expect two return values.
func (rl *RatelimiterManager) Allow(
	identifier string,
	capacity, refillRate float64,
) (bool, float64) {
	allowed, remaining, err := rl.AllowContext(
		context.Background(),
		identifier,
		capacity,
		refillRate,
	)
	if err != nil {
		return false, 0
	}
	return allowed, remaining
}

func (rl *RatelimiterManager) GetRemaining(identifier string) float64 {
	if store, ok := rl.store.(interface {
		GetRemaining(string) float64
	}); ok {
		return store.GetRemaining(identifier)
	}
	return 0
}

func (rl *RatelimiterManager) StartCleanup(
	cleanupInterval, maxIdle time.Duration,
) {
	cleaner, ok := rl.store.(interface {
		Cleanup(time.Duration)
	})
	if !ok {
		return // Redis keys expire using their TTL.
	}

	ticker := time.NewTicker(cleanupInterval)
	go func() {
		log.Printf(
			"Cleanup started: interval=%v, maxIdle=%v",
			cleanupInterval, maxIdle,
		)
		for range ticker.C {
			cleaner.Cleanup(maxIdle)
		}
	}()
}

func (rl *RatelimiterManager) cleanup(maxIdle time.Duration) {
	if cleaner, ok := rl.store.(interface {
		Cleanup(time.Duration)
	}); ok {
		cleaner.Cleanup(maxIdle)
	}
}

func (rl *RatelimiterManager) GetStats() Stats {
	total := atomic.LoadInt64(&rl.totalRequests)
	denied := atomic.LoadInt64(&rl.deniedRequests)
	allowed := atomic.LoadInt64(&rl.allowedRequests)

	rate := 0.0
	if total > 0 {
		rate = float64(denied) / float64(total) * 100
	}

	perClient := map[string]ClientStats{}
	if store, ok := rl.store.(interface {
		Snapshot() map[string]ClientStats
	}); ok {
		perClient = store.Snapshot()
	}

	return Stats{
		Total:         total,
		Allowed:       allowed,
		Denied:        denied,
		RejectionRate: fmt.Sprintf("%.2f%%", rate),
		ActiveClients: len(perClient),
		PerClient:     perClient,
	}
}
