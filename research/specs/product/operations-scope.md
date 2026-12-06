# Operations scope

The base product exposes exactly three Operations modules:

1. **Listeners** — create, start, stop, inspect, and remove listener endpoints. TLS material is an internal dependency, not a separate Operations page.
2. **Implants** — generate and download a personalized Windows EXE from one pinned template. A generic payload pipeline, arbitrary transforms, DLL, shellcode, and loader formats are outside the base product.
3. **Sessions** — enrollment/check-in state, live and historical session listing, operator metadata, and termination. Commands, task queues, file transfer, tunnels, and remote-management tools are separate future extensions.

Authentication, authorization, audit events, storage, and health reporting are platform services. They are required by Operations modules but do not create additional Operations navigation entries.

[`registry/operations.yaml`](../../registry/operations.yaml) is the machine-readable source of truth. A feature present in legacy research or current reimplementation code is not automatically part of the product scope.

## Implant build boundary

The EXE builder is a fixed recipe:

```text
pinned Windows EXE template
→ bounded listener/session configuration
→ configuration signature
→ deterministic embedding
→ EXE SHA-256 + build manifest
```

Adding another output format later requires a new builder extension. It must not add conditional branches to the EXE builder or revive a user-configurable transform graph.

