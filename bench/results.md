# Local HTTP load test

## Setup

- Two Go app processes on ports 18080 and 18081
- One Redis server and Vegeta on the same WSL machine
- 100 client keys
- Bucket capacity: 1,000,000 per client; refill: 0
- One 5-second warm-up; each measured run lasted 20 seconds
- WSL logical CPUs (`nproc`): 12

The large quota keeps this test focused on successful requests. These are local measurements, not production capacity.

To repeat a run:

```bash
vegeta attack -targets=bench/targets.txt -rate=2000 -duration=20s > /tmp/limiter.bin
vegeta report /tmp/limiter.bin
```

## Results

| Offered rate (req/s) | Run | Achieved (req/s) | p99 (ms) | HTTP 200 responses |
|---:|---:|---:|---:|---:|
| 500 | 1 | 500.02 | 2.06 | 10,000 |
| 1,000 | 1 | 999.99 | 4.30 | 20,000 |
| 2,000 | 1 | 1,999.83 | 18.66 | 39,999 |
| 2,000 | 2 | 1,999.97 | 1.75 | 40,000 |
| 2,000 | 3 | 1,999.91 | 2.53 | 39,999 |
| 4,000 | 1 | 3,999.43 | 126.36 | 79,998 |
| 4,000 | 2 | 3,999.87 | 43.37 | 80,000 |
| 4,000 | 3 | 3,680.66 | 2,914.00 | 79,970 |
| 4,000 | 4 | 3,999.37 | 25.02 | 80,000 |
| 4,000 | 5 | 3,992.26 | 118.56 | 79,977 |

All recorded responses were HTTP 200.

At 2,000/s, all three runs kept pace. Median p99 was 2.53 ms, with a range of 1.75–18.66 ms.

At 4,000/s, four of five runs nearly kept pace, but one developed a large backlog. Tail latency varied considerably. These results do not establish which component caused that variation or a dependable 4,000/s capacity.