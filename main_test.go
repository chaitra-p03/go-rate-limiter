package main

import (
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"net/http"
	"net/http/httptest"
	"rateLimiter/internal"
	"testing"
	"time"
)

func TestRouterLimitsDataButKeepsStatsAvailable(t *testing.T) {
	limiter := internal.NewratelimiterManager()

	// One request is allowed. The tiny refill rate keeps the test
	// from depending on timing.
	handler := newRouter(limiter, 1, 0.000001)

	makeRequest := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("X-API-Key", "alice")

		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}

	firstDataResponse := makeRequest("/api/data")
	if firstDataResponse.Code != http.StatusOK {
		t.Fatalf("first /api/data request: got %d, want %d",
			firstDataResponse.Code, http.StatusOK)
	}

	secondDataResponse := makeRequest("/api/data")
	if secondDataResponse.Code != http.StatusTooManyRequests {
		t.Fatalf("second /api/data request: got %d, want %d",
			secondDataResponse.Code, http.StatusTooManyRequests)
	}

	statsResponse := makeRequest("/stats")
	if statsResponse.Code != http.StatusOK {
		t.Fatalf("/stats after quota is exhausted: got %d, want %d",
			statsResponse.Code, http.StatusOK)
	}
}

func TestCheckRouteIsNotRegistered(t *testing.T) {
	limiter := internal.NewratelimiterManager()
	handler := newRouter(limiter, 10, 1)

	req := httptest.NewRequest(http.MethodPost, "/check", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, req)

	if response.Code != http.StatusNotFound {
		t.Fatalf("/check: got %d, want %d",
			response.Code, http.StatusNotFound)
	}
}

func TestConcurrentRoutersShareRedisQuota(t *testing.T) {
	server := miniredis.RunT(t)

	client1 := redis.NewClient(&redis.Options{Addr: server.Addr()})
	client2 := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		_ = client1.Close()
		_ = client2.Close()
	})

	router1 := newRouter(
		internal.NewRatelimiterManagerWithStore(
			internal.NewRedisStore(client1, time.Minute),
		),
		20, 0, // 20 tokens, no refill
	)
	router2 := newRouter(
		internal.NewRatelimiterManagerWithStore(
			internal.NewRedisStore(client2, time.Minute),
		),
		20, 0,
	)

	const requests = 100
	results := make(chan int, requests)
	start := make(chan struct{})

	for i := 0; i < requests; i++ {
		router := router1
		if i%2 == 1 {
			router = router2
		}

		go func(handler http.Handler) {
			<-start // Wait until all requests are ready.

			req := httptest.NewRequest(http.MethodGet, "/api/data", nil)
			req.Header.Set("X-API-Key", "same-client")
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, req)
			results <- response.Code
		}(router)
	}

	close(start) // Release all 100 requests.

	allowed, denied := 0, 0
	for i := 0; i < requests; i++ {
		switch code := <-results; code {
		case http.StatusOK:
			allowed++
		case http.StatusTooManyRequests:
			denied++
		default:
			t.Fatalf("unexpected response status: %d", code)
		}
	}

	if allowed != 20 || denied != 80 {
		t.Fatalf("got %d allowed and %d denied; want 20 and 80",
			allowed, denied)
	}
}

func TestRouterUsesRedis(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer client.Close()

	store := internal.NewRedisStore(client, time.Minute)
	router := newRouter(internal.NewRatelimiterManagerWithStore(store), 1, 0)

	request := func() int {
		req := httptest.NewRequest(http.MethodGet, "/api/data", nil)
		req.Header.Set("X-API-Key", "alice")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response.Code
	}

	if got := request(); got != http.StatusOK {
		t.Fatalf("first request: got %d, want 200", got)
	}
	if got := request(); got != http.StatusTooManyRequests {
		t.Fatalf("second request: got %d, want 429", got)
	}

	server.Close()

	if got := request(); got != http.StatusServiceUnavailable {
		t.Fatalf("after Redis stops: got %d, want 503", got)
	}
}