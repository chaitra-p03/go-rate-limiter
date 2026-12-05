package main

import (
	"context"
	"encoding/json"
	"flag"
	"github.com/redis/go-redis/v9"
	"log"
	"net/http"
	"os"
	"rateLimiter/internal"
	"strconv"
	"time"
)

func main() {
	port := flag.Int("port", 18080, "HTTP port")
	capacity := flag.Float64("capacity", 10, "tokens per client")
	refill := flag.Float64("refill", 1, "tokens added per second")
	flag.Parse()

	if *capacity < 1 || *refill < 0 {
		log.Fatal("capacity must be at least 1 and refill cannot be negative")
	}

	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}

	client := redis.NewClient(&redis.Options{Addr: addr})
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		log.Fatalf("cannot connect to Redis at %s: %v", addr, err)
	}

	store := internal.NewRedisStore(client, 10*time.Minute)
	limiter := internal.NewRatelimiterManagerWithStore(store)

	listenAddr := ":" + strconv.Itoa(*port)
	log.Printf("Rate limiter starting on %s", listenAddr)
	log.Fatal(http.ListenAndServe(listenAddr, newRouter(limiter, *capacity, *refill)))
}

// Passing in the limiter and policy lets tests build a router
// without starting a real server.
func newRouter(
	limiter *internal.RatelimiterManager,
	capacity float64,
	refillRate float64,
) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(limiter.GetStats())
	})

	limitedDataHandler := limiter.Middleware(
		capacity,
		refillRate,
	)(http.HandlerFunc(dataHandler))

	mux.Handle("/api/data", limitedDataHandler)

	return mux
}

func dataHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"message": "ok"}`))
}
