# SpecterInsight clean-room reimplementation

This directory contains the independent Go and TypeScript implementation described by the research plan. It does not contain decompiled C# or redistributed product binaries.

## Implemented management plane

- normalized manifest and registered router coverage for all 202 generated REST client operations;
- OpenAPI 3.1 index generated from the pinned `ApiClient.dll` interface;
- compatible PostgreSQL baseline: 36 tables, 10 enums and 81 observed indexes;
- username/password authentication, JWT access tokens and rotating refresh cookies;
- full user/role CRUD with last-admin protection, documentation/search/index, settings and event history;
- authenticated WebSocket events with cursor replay after reconnect;
- responsive React workflows for the researched operator screens, including loading, empty, error and permission-aware states;
- authenticated audit events from PostgreSQL through Go and WebSocket to the browser;
- live TLS listeners, X.509 key-pair management, personalized Windows implants, payload pipelines, scripts, wordlists, PowerShell modules and workflows;
- versioned CRUD resources for tunnels, WinRM, AI, network intelligence, files and updates;
- persistent jobs with lifecycle, cancellation, attempts and audit events;
- a machine-readable capability registry shared by blocked-route responses and the browser matrix;
- opt-in deterministic compatibility adapters for unimplemented legacy integrations;
- version-2 payload pipelines applied directly to Windows PE templates during implant generation, plus the retained version-1 bounded DAG worker;
- legacy simulator routes plus a separate signed, bounded gzip/binary gateway and standalone cross-platform beacon with golden vectors;
- evidence-pinned legacy DTOs and database-backed endpoints for the remaining compatibility catalogs.

The original simulator routes remain for compatibility tests. A separate
agent plane now lives under `/api/agent/v1/*`: it uses bounded gzip/binary
frames, one-use enrollment tokens, rotating per-beacon identities, signed
nonce/sequence/timestamp requests, leased versioned task envelopes, explicit
acknowledgements and idempotent results. Envelope v1 retains bounded `echo`,
`system-info` and cancellable `sleep`; envelope v2 adds direct `exec`, explicit
`sh`/`cmd`/PowerShell interpreters and remote-file retrieval with streamed,
bounded output archived in S3. The standalone
`cmd/beacon` process is built as `/app/specter-beacon`; it is not hosted by the
API process. This is an evidence-informed safe protocol, not a claim that the
unobserved legacy wire session has been reproduced byte-for-byte. Protocol
evidence, golden vectors and the restart scenario are in
[`research/experiments/gateway-protocol`](../research/experiments/gateway-protocol/README.md).
The current pipeline worker accepts deterministic transforms and receives no
management database credentials. These are the delivered baseline, not the
final compatibility target. The superseded boundary is retained in
[`ADR 0001`](docs/adr/0001-safe-compatibility-boundary.md); the active completion
architecture, capability states and enablement gates are defined by
[`ADR 0003`](docs/adr/0003-full-compatibility-execution-plane.md).

The typed catalog groups use the original paths and camel-case JSON representations. Their independently described field catalog is in `contracts/dto-catalog.json`, pinned to the ApiClient artifact SHA-256/MVID and static managed-metadata evidence. Every enabled listener binds the port from its root HTTPS URL inside the configured `SPECTER_AGENT_PORT_MIN`/`MAX` range. Enabling starts it, disabling or deleting the last callback on a port stops it, and multiple hostnames on one port use SNI certificate selection without a server restart. Compose publishes ports 8443–8453 by default. The certificate catalog generates RSA-3072 X.509 key pairs, imports matching PEM certificate/private-key pairs and exports the public CA. Private keys are never returned by the API, but are stored in PostgreSQL because the gateway needs them for hot TLS selection; production deployments should protect and encrypt the database volume.

Scripts queue version-2 shell tasks to a selected beacon. A wordlist expands `{{ENTRY}}` and `{{INDEX}}`, while request variables expand `{{NAME}}`; expansion is bounded to 100 entries. Uploaded PowerShell modules are bounded to 48 KiB and are prepended to the operator-supplied command before a task is queued. Workflow code cells are queued in cell order as individual PowerShell tasks. Version-2 payload pipelines currently support bounded random or hexadecimal PE trailers and are applied before the personalized implant overlay is embedded. The license screen and writable license API were removed; the pinned legacy compatibility route returns `410 Gone`.

PowerShell notebook session routes that model a long-lived interactive runspace remain unavailable; workflow execution uses the normal beacon task channel. AI function definitions use a versioned fixture DSL limited to deterministic `echo`, `concat` and `sha256` operations; unknown fields and execution-shaped operations are rejected.

AI sessions persist the legacy lifecycle, profile snapshot, plan, user messages, approvals and results. The only advertised model is `fixture-deterministic`; creating or resuming a session changes database state but never starts a model process or calls an external provider.

Administration catalogs use typed `ArtifactInfo`, version and update-status DTOs. Administrators can ingest bounded artifact content (16 MiB), which is stored with SHA-256 provenance and served by the legacy artifact download route. Update packages are bounded to 32 MiB, rejected unless `X-Content-SHA256` matches, catalogued by a canonical four-part version and served by the legacy client route. Package installation, signature verification and rollback remain worker responsibilities.

Network Intelligence uses the legacy normalized host, IP-address and open-port tables with typed DTOs, validated IP/CIDR input and cascading host deletion. The web map reads these exact endpoints instead of the generic resource registry.

## Run locally

```bash
cd reimplementation
cp .env.example .env
# Replace both secrets in .env before starting.
docker compose --env-file .env up --build
```

Open `http://localhost:3000` and sign in with the configured bootstrap account. The bootstrap password is used only when the account does not already exist.

For the local Compose stack, `SPECTER_SYNC_BOOTSTRAP_ADMIN_PASSWORD=true` also reconciles the configured bootstrap account on startup: it re-enables it, updates its password, ensures the `admin` role and revokes its refresh sessions. This makes the password in `.env` authoritative for a lab restart. Production defaults to no synchronization; omit the variable or set it to `false` there after initial provisioning.

The data-plane Compose network is internal. The web proxy additionally joins a narrow edge network and is the only service published to the host; PostgreSQL and the Go API are not directly exposed.

Production deployments must configure `SPECTER_S3_ENDPOINT`, access key,
secret key and bucket. Legacy `bytea` rows remain readable until the separate
`specter-object-migrate` pass completes, but new artifact, update, release,
task-output and beacon-file content fails closed when object storage is absent.

Real adapter probes are disabled by default. Set `SPECTER_ENABLE_REAL_ADAPTERS=true` only in an isolated environment after configuring explicit adapter endpoints. Deterministic compatibility adapters are also disabled by default; enable `SPECTER_ENABLE_FIXTURES=true` only when explicitly exercising legacy adapter contracts.

### Beacon quick start

First confirm that **Listeners** shows an online callback and that **Payload
Pipelines** has an enabled version-2 pipeline. Open **Implants**, select the
Windows amd64 template, the listener and pipeline, enter an implant name and
callback interval, then choose **Generate and download EXE**. The server streams
one personalized executable: the HTTPS endpoint, provisioned beacon identity and
private laboratory CA are stored in a bounded integrity-checked PE overlay. No
sidecar configuration, certificate or state file is required. Runtime cursor,
sequence and pending-result state remains in memory, as in the researched
SpecterInsight payload model; restart-safe request sequences are initialized from
the synchronized system clock. Copy the downloaded file to the Windows host and
run it directly. Release builds use the Windows GUI subsystem, so the
beacon remains a background process without a Command Prompt window; console
programs launched as tasks are also hidden while their redirected output is
returned to the operator. The provisioned agent appears as pending under
**Sessions** and becomes online after its first callback. Select it and use the
session console to queue PowerShell, `cmd.exe` or direct-executable tasks; stdout
and stderr stream into the transcript while the command is still running.
An executable generated before this change must be stopped and regenerated from
**Implants**; changing the server does not rewrite a file already copied to a VM.

The standalone flags remain available for development and diagnostics. An
administrator can create a token with `POST /api/gateway/enrollment-tokens`
(`{"ttlSeconds":600}`) and start an unpersonalized binary explicitly:

```bash
/app/specter-beacon \
  -endpoint https://gateway.lab.example:8443 \
  -ca-bundle /etc/specter/lab-ca.pem \
  -enrollment-token "$ONE_USE_TOKEN" \
  -agent-id lab-agent-01 \
  -interval 5s \
  -state /var/lib/specter-beacon/state.json
```

Queue a version-1 compatibility task or a version-2 `exec`, `shell` or
`file-download` envelope through
`POST /api/gateway/agents/{id}/tasks`; include a unique `idempotencyKey`, UTC
`deadline` and an optional `timeoutMs` (60 seconds by default, five minutes
maximum). Cancel it through
`POST /api/gateway/agents/{id}/tasks/{taskID}/cancel`. Identity controls are
`POST /api/gateway/agents/{id}/{disable|enable|rotate|revoke}`. The returned
token or rotated identity is displayed once and must be stored outside the
management database.

Plain HTTP is rejected. The `-allow-insecure-loopback` flag exists only for an
explicit `localhost`/loopback laboratory and never disables certificate
verification for TLS. Network retries use bounded jitter and exponential
backoff. Agent state, pending results, cursor and sequence are atomically stored
in the configured state file only for this standalone diagnostic mode.
Personalized Windows payloads use their embedded provisioned identity and keep
the same runtime data in memory, leaving no JSON or temporary state beside the
executable.

The API enables callback listeners only when `SPECTER_AGENT_TLS_CERT` and
`SPECTER_AGENT_TLS_KEY` are both configured. `SPECTER_AGENT_PORT_MIN` and
`SPECTER_AGENT_PORT_MAX` default to 8443 and 8453; the same range is published
by Compose. Agent routes reached through the plain management listener return
`426 Upgrade Required`.

Artifact content additionally supports ordered, non-resumable v1 chunk
transfers under `/api/artifact-transfers`. Manifests pin size and SHA-256;
publication happens only after digest verification and an atomic temporary-file
rename. Paths, file size, chunk size/count and concurrent incomplete transfers
are bounded.

Reproducible beacon release inputs are pinned in `go.mod`, `go.sum` and the
Docker base-image digest. `make beacon-matrix sbom checksums VERSION=<version>`
builds the supported matrix and emits deterministic SPDX plus SHA-256 files;
`make sign COSIGN_PRIVATE_KEY=...` signs the checksum manifest without storing
the release key in the repository.

Fixture adapters also expose bounded operation-specific previews under `/api/adapters/{name}/fixture/{operation}`. SMTP and ACME operations return deterministic preview/order IDs without delivery or issuance; remote-session fixtures return empty inventories and never accept command execution.

## Verify

```bash
python3 -m unittest discover -s tests -v
docker build --target test -t specter-reimplementation-test .
cd web && pnpm install --frozen-lockfile && pnpm run check && pnpm test && pnpm run build
```

The Go test target includes a runtime contract-coverage test. It loads the pinned manifest and verifies all 202 unique method/path pairs against the actual `http.ServeMux`; a manifest-only entry is not counted as implemented.

The PostgreSQL integration profile exercises concurrent leasing plus a real
gateway/beacon lifecycle with enrollment, task/result flow and beacon and
gateway restarts. A bounded fuzz target feeds malformed data to every frame
decoder. The multi-hour gate is explicit:

```bash
SPECTER_JWT_SECRET='01234567890123456789012345678901' \
SPECTER_ADMIN_PASSWORD='local-compose-placeholder' \
make soak SOAK_DURATION=4h
```

The soak duration must be at least one minute. It rotates v1 echo, v2 exec,
v2 shell and remote-file retrieval through the complete PostgreSQL,
gateway, beacon and object-store path once per second, while checking dispatch
counts plus goroutine and file-descriptor growth. Passing the short
suite alone does not promote gateway capabilities to `runtime-verified`; that
state requires the full matrix, including a recorded multi-hour soak.

For a full integration check, start Compose, authenticate, generate a Windows
implant and run it on the isolated Windows VM. It must appear in **Sessions**.
Queue a command there and confirm its output and audit event. Restarting the
server must reconnect the event stream and replay events after the browser's
last cursor without duplicates.

The same live path is available as a headless smoke test:

```bash
SPECTER_ADMIN_PASSWORD='your configured password' node tests/smoke.mjs
```

The Playwright suite verifies the same running stack through the rendered login,
navigation, scenario, event and logout workflows in Chromium:

```bash
cd web
pnpm exec playwright install chromium
SPECTER_ADMIN_PASSWORD='your configured password' pnpm run test:e2e
```

## Documentation viewer

The web documentation viewer accepts both nested `name`/`contents`/`children` entries observed in the research and the current store's flat slash-separated paths. It supports collapsible navigation, explicit search loading/error/empty states, and reloads without clearing the last successfully loaded document. It aborts superseded requests on dependency changes and unmount. This is a deliberate web UX improvement over the response-order behavior documented in `../research/reports/topics/documentation-ui-semantics.md`. Document content is displayed as escaped text with preserved line breaks, not rendered HTML or full Markdown. The REST contracts and database remain unchanged.

Run the standalone tree/selection tests with `cd web && pnpm run test:docs` on the pinned Node version. On Node 22.16, use `node --experimental-strip-types --test tests/documentation.test.mjs` instead.

## Reproduce generated contracts

Extract `SpecterInsight.ApiClient.dll` and its PDB from the local archive into a temporary directory, decompile there with ILSpy, and run:

```bash
python3 tools/extract_contracts.py \
  --source /tmp/ilspy/SpecterInsight.ApiClient/SpecterInsightClientGenerated.cs \
  --assembly /tmp/ilspy/SpecterInsight.ApiClient.dll \
  --output contracts/manifest.json \
  --openapi contracts/openapi.json

python3 tools/export_schema.py \
  --catalog ../research/experiments/stage5/evidence/postgres-catalog.json \
  --output migrations/001_legacy_baseline.sql
```

The scripts fail if the expected 202-operation contract is not recovered. Temporary ILSpy output must not be copied into the repository.

### Offline research reports and evidence integrity

The standalone laboratory audit can be summarized, compared and rendered to static HTML using `tools/research_reports.py`. `tools/evidence_integrity.py` verifies the SHA-256 baseline for the research reports and ADR documents. Both are local-only Python standard-library utilities. See [the offline workflow](docs/offline-research-workflow.md) for commands, formats and verification limits.

### Research Scenario Engine

The independent **Research → Scenario Engine** runs fixed fictional measurement
quality scenarios and persists results in PostgreSQL. See
[the module documentation](docs/research-scenarios.md) for API, scenarios and
validation. This extension is not part of the legacy compatibility manifest.

### Offline measurement replay

**Research → Measurement Replay** provides a browser-local timeline for two
fictional measurement recordings, with stepwise playback, backward seeking and
quality statistics. It is independent of the gateway and existing scenario API.
See [the replay documentation](docs/measurement-replay.md).

### Research journal

The administrator-only Research Journal displays ordered, persisted events for fictional measurement scenario reports. See [research-journal.md](docs/research-journal.md) for migration, API, and verification details. It is separate from the operational event hub.

### Research plugins

**Research → Research Plugins** offers three built-in browser-local reports for
fixed classroom measurement fixtures, with selection and tabular results. It is
not a general-purpose plugin loader. See [research-plugins.md](docs/research-plugins.md).
