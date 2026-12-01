## Redis Design

Problem: If the service runs on multiple servers, they need to share each client’s quota. Right now, each MemoryStore has its own map as it is in-memory, so a client can get a separate bucket on each server.

Solution: Store the bucket state in Redis so all servers use the same one. Each rate-limit check now needs a network call to Redis, which adds latency and means rate limiting depends on Redis being available. The token update also needs to be atomic so two requests can’t use the same token.

## Redis

Redis (Remote Dictionary Server) is an open-source, in-memory, key-value data structure store used primarily as a high-performance distributed cache and message broker. 

Lua Script? 

3 approaches to concurrency in redis 
1. built in atomic commands - single commands that run in one step
2. transactions - not like SQL transaction, queues up all operations blindly until the transaction completes
3. lua scripting - conditional logic allowed, runs atomically

Then the test creates two RedisStore instances that use the same temporary Redis server. One spends the tokens; the other sees the depleted bucket and gets denied. That confirms they share state. It doesn’t yet mean the app is using Redis - the app still uses MemoryStore.

## How this RedisStore works

Each client has a Redis key containing its token count and last refill time. On each request, a Lua script gets Redis's current time, refills tokens up to capacity, spends one token if available, saves the new state, and returns whether the request was allowed and how many tokens remain. The key expires after an idle period.

The script makes the read -> refill -> decide -> write sequence atomic, so concurrent requests cannot spend the same token. If Redis fails, Allow returns an error; the middleware responds with 503.

## Connecting Redis to the actual app

### What was working before
I had written RedisStore and a test for it. The test called RedisStore directly and proved that two copies could use the same quota. But when I started the web app, main.go still chose MemoryStore. So the Redis test passed while real requests to /api/data continued using memory.

### Why I changed Store
The manager accepts something called a Store. In Go, a type can be used as a Store only if it has every method listed in the Store interface.

I had listed four methods: Allow, GetRemaining, Cleanup and Snapshot. RedisStore had Allow, but not the other three. Go therefore would not let me plug RedisStore into the manager.

I changed the interface to require only Allow, because that is the operation the rate limiter needs to decide whether a request can proceed. MemoryStore still has its extra methods for cleanup and detailed stats.

### What main.go does now
At startup, the app connects to Redis and checks that the connection works. It then gives RedisStore to the manager. Requests to /api/data now spend tokens from Redis instead of from a map inside the Go app.

If Redis cannot be reached while handling a request, the app returns 503.
If Redis is working but the client's tokens are used up, it returns 429.

### What I checked
A test calls the HTTP route and checks that it enforces the Redis quota. I also sent requests manually: they worked, then returned 429, then worked again after tokens refilled.

### What /stats means now
The token quota is shared through Redis. The request counts in /stats still belong only to this running copy of the Go app. Detailed per-client stats are not available in Redis mode yet.