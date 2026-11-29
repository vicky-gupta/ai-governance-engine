# Benchmark: how much time does the gateway add?

Every request through the gateway is authenticated, rate limited, checked
(model catalog, token budget, personal data, policy), written to the audit
log and metered. This measures what all of that costs.

## Method

`cmd/bench` sends the same request twice: **straight to the model
provider**, and **through the gateway**. The provider is the demo's mock
(`cmd/mockllm`) with its delay set to 0, so it answers in about 0.2 ms and
the difference is the gateway's own work.

Three requests, 300–400 times each, after 20 unmeasured warm-up requests:

| Scenario | What it exercises |
|---|---|
| plain text | every check, nothing to redact |
| personal data | an email, an IBAN and a phone number: redacted, and the originals stored encrypted |
| tool call | the tool policy, and the tool guard holding back the whole answer until it's checked |

Each runs with **1 request in flight** (pure latency) and **10 in flight**
(under load). The time per check comes from the gateway's own metrics
(`aigov_check_duration_seconds`).

**Machine:** one cloud VM with **2 vCPUs** (Xeon, 2.1 GHz), shared by
*everything*: the gateway, Postgres, Redis, the NER sidecar, the mock
provider and the benchmark itself. Treat the results as a lower bound;
on separate machines the gateway would do better under load.

## Results

Time added by the gateway, in milliseconds (range across the three scenarios):

| Setup | In flight | Added, p50 | Added, p95 | Throughput |
|---|--:|--:|--:|--:|
| Core (no NER) | 1 | 2.5 – 3.3 | 3.8 – 5.6 | 264 – 357 req/s |
| Core (no NER) | 10 | 12.9 – 19.0 | 18.5 – 29.2 | 491 – 718 req/s |
| With NER | 1 | 9.9 – 12.5 | 13.2 – 14.9 | 78 – 92 req/s |
| With NER | 10 | 74.0 – 83.0 | 100.7 – 122.8 | 115 – 132 req/s |

Average time per check:

| Check | No NER, 1 in flight | With NER, 1 in flight | With NER, 10 in flight |
|---|--:|--:|--:|
| model_policy | < 0.01 ms | < 0.01 ms | < 0.01 ms |
| token_budget | < 0.01 ms | < 0.01 ms | < 0.01 ms |
| pii_redaction | 0.25 ms | **8.0 ms** | **73.9 ms** |
| policy (OPA) | 0.25 ms | 0.30 ms | 0.40 ms |

Go micro-benchmarks, in process, no database (`go test -run '^$' -bench . -benchmem`):

| Benchmark | Time | Memory |
|---|--:|--:|
| Redact a message with the built-in patterns (`internal/pii`) | 35 µs | 30 KB, 59 allocations |
| One policy decision on the real policy (`internal/policy`) | 127 µs | 40 KB, 867 allocations |

## What it means

**The gateway's core costs about 3 ms per request.** Authentication,
rate limit, all checks, the hash-chained audit write and metering together.
The checks themselves take under a millisecond; the rest is most likely
the round trips to Postgres (key lookup, audit log, usage) and Redis. Next to
a model that takes 500 ms to several seconds to answer, 3 ms is noise.

**Finding names (NER) is the expensive part.** About 8 ms per request
when idle, and it queues under load: the sidecar runs one Python worker,
and spaCy is CPU-bound, so at 10 requests in flight they wait for each
other (74 ms on average). It sets the throughput limit, about 120 req/s
here, against 500–700 without it.

Ways to scale it, from cheapest:

1. **More NER workers or replicas.** Each worker holds the models in memory (about 1 GB), so this costs memory, not code.
2. **Only for the AI systems that need it.** A system that never sees free text about people could skip NER. That would be a per-system setting; it doesn't exist yet.
3. **A faster model.** The `*_sm` spaCy models are quicker and less accurate; a trade-off for each deployment to make.

**Personal data costs a little more than plain text** (+0.8 ms at p50):
each replaced value is encrypted and stored in the vault so it can be
restored later. **Tool calls** cost about the same when idle (within a
millisecond), and more under load, because the whole answer is held until
the tool policy has checked it.

## Run it yourself

With the demo running (`docker compose -f demo/docker-compose.yml up -d`):

```powershell
# Make the mock answer instantly, so only the gateway's time is measured
$env:MOCK_LATENCY = "0s"
docker compose -f demo/docker-compose.yml up -d mockllm
Remove-Item Env:MOCK_LATENCY

# Pure latency, then under load
docker compose -f demo/docker-compose.yml --profile bench run --rm bench -n 400 -c 1
docker compose -f demo/docker-compose.yml --profile bench run --rm bench -n 400 -c 10

# The in-process benchmarks
go test -run '^$' -bench . -benchmem ./internal/pii ./internal/policy
```

The benchmark runs inside the demo's Docker network, so Docker's port
forwarding on the host doesn't add to the times. It sends as `support-bot`
and raises that system's rate limit to 1,000,000 per minute: use it on the
demo or a test database, never on a real one.
