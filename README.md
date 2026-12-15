# AI Governance Gateway [![Try it live](https://img.shields.io/badge/Try_it_live-Playground-2343b0?style=for-the-badge)](https://vicky-gupta.github.io/ai-governance-engine/)

🔗 **Live playground(Click Here👉): [vicky-gupta.github.io/ai-governance-engine](https://vicky-gupta.github.io/ai-governance-engine/)**

Every request is tied to a registered AI system, checked against your rules, stripped of personal data, routed only to providers in allowed regions, and written to a tamper-evident audit log. Risky requests and tool calls wait for a named human reviewer. Compliance staff get a dashboard and sealed reports; operators get Prometheus metrics and alerts.

It speaks the OpenAI API, so an existing app only changes its base URL.

[![CI](https://github.com/vicky-gupta/ai-governance-engine/actions/workflows/ci.yml/badge.svg)](https://github.com/vicky-gupta/ai-governance-engine/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-gateway-00ADD8)
![OPA](https://img.shields.io/badge/policies-OPA%20%2F%20Rego-7D9199)

> **Not legal advice.** The gateway produces evidence and enforces technical controls. Whether that is enough for your obligations is for your legal and compliance team to decide.

---

## Try it in one command

No API keys needed: a mock model provider stands in for real models.

```bash
docker compose -f demo/docker-compose.yml up --build -d
docker compose -f demo/docker-compose.yml logs -f seed
```

The first build takes a few minutes (it downloads five spaCy language models). The seed then registers three AI systems and runs twelve scenarios, one for each kind of decision, and checks each outcome:

| # | Scenario | AI system | Outcome |
|--:|---|---|---|
| 1 | Ordinary question | support-bot | 200 |
| 2 | Email and IBAN in the prompt | support-bot | 200, the model only sees `[EMAIL_1]`, `[IBAN_1]` |
| 3 | Model not in the approved catalog | support-bot | 403 block |
| 4 | Blocked term in the request | support-bot | 403 block |
| 5 | Blocked term in the model's answer | support-bot | 403 block |
| 6 | Tool that isn't approved for this system | support-bot | 403 block |
| 7 | Refund of 40 EUR (tool call) | support-bot | 200 |
| 8 | Refund of 250 EUR (tool call) | support-bot | 403 held for a reviewer |
| 9 | Credit decision about a person | loan-agent | 403 held for a reviewer |
| 10 | High-risk system on a US-hosted model | loan-agent | 403 block |
| 11 | High-risk system asking to stream | loan-agent | 403 block |
| 12 | Social scoring (AI Act Art. 5) | social-scorer | 403 block |

Then open:

| | |
|---|---|
| **Dashboard** | http://localhost:8080/ui/ (Compliance: `demo-admin-token`; Reviewer: the token the seed prints) |
| **Grafana** | http://localhost:3001 (admin / admin) |
| **Prometheus alerts** | http://localhost:9090/alerts |

`docker compose -f demo/docker-compose.yml down -v` removes everything. All secrets in `demo/` are fixed and public: demo only.

---

## What it does, and what it supports

| Control | How | Supports |
|---|---|---|
| **AI system registry** | Every API key belongs to a registered system with an owner, purpose and risk tier (minimal, limited, high, unacceptable). Unacceptable-risk systems are refused outright. | AI Act Art. 5, Art. 26 |
| **Approved models and regions** | A catalog lists the models each provider may serve and where it is hosted. High-risk systems may only use EU-hosted models. | GDPR Art. 44–49 |
| **Personal data redaction** | Emails, IBANs, card numbers, phone numbers, German tax IDs and Spanish DNIs by pattern; names and places with a Presidio + spaCy sidecar (de, en, fr, es, it). The model sees `[EMAIL_1]`; originals are encrypted (AES-256-GCM) in a vault, revealed only through an audited admin call, and erasable on request. | GDPR Art. 5(1)(c), Art. 17 |
| **Policy as code** | Rules in Rego (Open Policy Agent), reloaded every two seconds; a version that doesn't compile is rejected and the last good one stays. Rules for requests, tool calls and answers, each with tests. | |
| **Tool-call guard** | A model's tool calls are checked before the agent can run them: unapproved tools are blocked, risky ones (e.g. refunds over 100 EUR) held. | AI Act Art. 14 |
| **Answer guard** | The model's answer is checked before it is delivered: for personal data the model came up with itself, and for content the policy forbids. A streamed answer can only be checked after it went out, so high-risk systems may not stream. | GDPR Art. 5(1)(c) |
| **Human oversight** | Held requests and tool calls wait for a named reviewer, who decides on exactly the content shown (a hash of it is checked). An approved tool call is replayed as approved: the model is not asked again. | AI Act Art. 14, GDPR Art. 22 |
| **Tamper-evident audit log** | Every decision, with the checks it went through, in a SHA-256 hash chain in Postgres. One call verifies the whole chain. | AI Act Art. 12, Art. 26 |
| **Compliance reports** | Per system and period: decisions, redactions, routing, human oversight, usage, integrity. Sealed with a hash that is itself recorded in the audit log, so a saved report can be verified later. | GDPR Art. 30, AI Act Art. 26 |
| **Rate limits and token budgets** | Per system, in Redis and Postgres. | |
| **Observability** | Prometheus metrics (decisions, time per check, provider latency, tokens), a provisioned Grafana dashboard, eight unit-tested alert rules. | |

The articles are where each control helps, not a claim of compliance. Each report prints the same kind of mapping, with that disclaimer.

---

## How it works

```mermaid
flowchart TD
    App["AI system<br/>(your app or agent)"]
    Auth["① API key → registered AI system<br/>owner · purpose · risk tier"]
    Limit["② Rate limit"]
    Checks["③ Request checks<br/>model catalog + region<br/>token budget<br/>personal data → [EMAIL_1]<br/>policy (OPA)"]
    Provider["Model provider<br/>(only allowed regions)"]
    Guards["⑤ Answer checks<br/>tool calls · answer text"]
    Audit[("⑥ Audit log<br/>hash chain, Postgres")]
    Review["Human reviewer<br/>dashboard /ui"]
    NER["NER sidecar<br/>Presidio + spaCy"]
    Redis[("Redis")]

    App -->|"OpenAI API"| Auth --> Limit --> Checks
    Checks -->|"④ redacted request"| Provider
    Provider -->|"answer"| Guards
    Guards -->|"recorded first, then delivered"| Audit
    Audit -->|"checked answer"| App
    Checks -.->|"hold"| Review
    Guards -.->|"hold"| Review
    NER --- Checks
    Redis --- Limit

    classDef gw fill:#131C31,stroke:#FBBF24,color:#E2E8F0
    classDef ext fill:#0F172A,stroke:#475569,color:#CBD5E1
    classDef human fill:#0F172A,stroke:#2DD4BF,color:#E2E8F0
    class Auth,Limit,Checks,Guards gw
    class App,Provider,NER,Redis,Audit ext
    class Review human
```

1. **Who is calling?** The API key identifies the AI system, and with it the risk tier and the rules that apply.
2. **Rate limit.** Counters in Redis, shared by every gateway instance.
3. **Request checks, in order.** Each one can allow, modify, hold or block, and later checks see the modified request. Personal data is redacted *before* the policy runs, so the policy (and everything after it) only ever sees redacted text. Terms the policy blocks are never redacted as names, so it can still see them.
4. **Forward.** Only the redacted request leaves, and only to a provider in an allowed region.
5. **Answer checks.** The whole answer is held back until its tool calls and its text are checked. A streamed answer passes through as it comes and is checked afterwards (recorded, but too late to stop), which is why high-risk systems may not stream.
6. **Record, then answer.** The decision is written to the audit log first. If it can't be recorded, the answer is withheld.

### It fails closed

| If this is down … | the gateway … |
|---|---|
| Postgres (audit log) | withholds every answer: nothing goes out unrecorded |
| NER sidecar | blocks requests: it can't promise names are removed |
| The policy can't be evaluated | blocks |
| A reviewer decision can't be recorded | refuses the decision |
| Redis | **lets requests through without a rate limit**, logs it and counts it in a metric. This is the one deliberate exception: a missing rate limit is a smaller risk than an outage. |

`/readyz` reports `ready`, `degraded` (Redis down) or `not ready` (503), so a load balancer can act on it.

---

## Use it from your app

Point any OpenAI-compatible client at the gateway and use a gateway API key:

```python
from openai import OpenAI

client = OpenAI(base_url="http://localhost:8080/v1", api_key="aigov_…")
reply = client.chat.completions.create(
    model="demo-eu-small",  # must be in the gateway's catalog
    messages=[{"role": "user", "content": "Where is my order A-1001?"}],
)
```

Every response carries `X-Request-ID` (find it in the audit log) and `X-Aigov-Decision` (`allow`, `modify`, `hold` or `block`). A held request returns 403 with an approval ID; once a reviewer approves it, the agent sends the same request again with `X-Aigov-Approval: <id>`.

---

## Running it for real

The demo is a starting point. For your own setup:

1. **Run Postgres, Redis and the NER sidecar** (`ner/` has its Dockerfile).
2. **Write your catalog** (`providers.json`): providers, their regions, their models, and which regions each risk tier may use. API keys are read from the environment variables it names.
3. **Write your policies** in `policies/` (start from the ones here and their tests).
4. **Start the gateway** (`docker build -t aigov .`) with:

| Variable | Default | |
|---|---|---|
| `ADMIN_TOKEN` | *(required)* | For the admin API and the dashboard. At least 16 characters. |
| `PII_VAULT_KEY` | *(required)* | 32 random bytes, base64. Encrypts the PII vault. Losing it makes stored values unreadable. |
| `DATABASE_URL` | `postgres://aigov:aigov@localhost:5432/aigov?sslmode=disable` | Migrations run at startup. |
| `REDIS_URL` | `redis://localhost:6379/0` | |
| `NER_URL` | *(empty)* | The NER sidecar. Without it, only pattern-based redaction runs (and the gateway says so at startup). |
| `PROVIDERS_FILE` | `providers.json` | |
| `POLICY_DIR` | `policies` | |
| `GATEWAY_ADDR` | `:8080` | |
| `DEFAULT_RATE_LIMIT_RPM` | `60` | For systems without their own limit. |
| `APPROVAL_TTL` | `24h` | How long a held request can be approved and used. |
| `METRICS_ADDR` | `127.0.0.1:9091` | `/metrics` on its own port; `off` turns it off. |
| `METRICS_TOKEN` | *(empty)* | Bearer token for `/metrics`. Set it whenever `METRICS_ADDR` isn't localhost. |

5. **Register your AI systems, create their keys and reviewers** through the admin API:

| Endpoint | |
|---|---|
| `POST /admin/systems`, `GET /admin/systems` | Register and list AI systems |
| `POST /admin/systems/{id}/keys`, `DELETE /admin/keys/{id}` | API keys (shown once) |
| `PUT/DELETE /admin/systems/{id}/rate-limit`, `…/token-budget` | Per-system limits |
| `POST /admin/reviewers`, `GET /admin/reviewers`, `DELETE /admin/reviewers/{id}` | Human reviewers (token shown once) |
| `GET /admin/audit`, `GET /admin/audit/verify` | Audit log and chain check |
| `GET /admin/usage?month=YYYY-MM` | Tokens per system |
| `GET /admin/reports/systems/{id}?from&to&format=json\|html`, `POST /admin/reports/verify` | Sealed reports |
| `GET /admin/pii/{request_id}`, `POST /admin/pii/erase` | Reveal (audited) and erase personal data |
| `GET /review/approvals`, `…/{id}`, `POST …/{id}/approve\|reject` | For reviewers, with their own token |

Or use the dashboard at `/ui/`, which covers the read side and the reviewer workflow.

---

## Performance

Measured with `cmd/bench` against a mock provider that answers instantly, so only the gateway's own time counts ([full write-up](docs/benchmark.md)):

| | Added per request (p50) |
|---|--:|
| Gateway core: auth, rate limit, checks, audit write, metering | **≈ 3 ms** |
| With name detection (NER sidecar) | ≈ 12 ms |
| One policy decision (OPA, in process) | 0.13 ms |
| Pattern-based redaction of a message (in process) | 0.035 ms |

Name detection is the expensive part and the throughput limit; it scales with more sidecar workers.

---

## Project layout

```
cmd/gateway        the gateway
cmd/mockllm        mock model provider (demo, benchmark)
cmd/demo-seed      demo setup + twelve-scenario smoke test
cmd/bench          latency benchmark
internal/          one package per concern: auth, ratelimit, checks, pii, vault, policy,
                   toolguard, outputguard, approval, audit, report, usage, metrics, …
policies/          Rego policies and their tests
ner/               the NER sidecar (Python, Presidio, spaCy)
web/               the dashboard (React, TypeScript), embedded into the gateway
deploy/            Prometheus config, alert rules and tests, Grafana dashboard
demo/              the one-command demo
docs/              benchmark write-up
```

**Development:** `go test ./...` (set `TEST_DATABASE_URL` and `TEST_REDIS_URL` to include the database tests), `cd web && npm run dev` for the dashboard, `docker run … promtool test rules` for the alerts. CI runs all of it, plus the demo's twelve scenarios as an end-to-end test.

**Built with** Go · PostgreSQL · Redis · Open Policy Agent · Microsoft Presidio · spaCy · Prometheus · Grafana · React · TypeScript · Docker · GitHub Actions

---

## Limitations

Known, and written down on purpose:

- **Name detection misses some short, mixed-language text.** "My name is Anna Schmidt and I live in Berlin" is detected as German and the name is missed; in longer text it is found. Pattern-based data (emails, IBANs, …) is not affected.
- **IBAN-like strings that fail the checksum are not redacted** (a mistyped IBAN stays visible).
- **The output guard checks the answer's `content`**, not reasoning fields some models return separately.
- **One token per role.** The dashboard signs in with the admin token or a reviewer token; there is no SSO, and no read-only auditor role yet. Reviewers see every system's queue.
- **Token budgets are soft:** a request is checked against what was used before it, so the last request of a month can overshoot.
- **Metrics are for operations, not evidence.** The audit log is the record.
- **No alert notifications** (Alertmanager isn't set up) and **no distributed tracing**.

## License

See [LICENSE](LICENSE).
