# Extensibility contract

Extensibility is modular composition, not generic CRUD and not runtime loading of arbitrary code.

Each operation is a self-contained module with a stable descriptor. The backend module owns its API routes, storage migrations, lifecycle hooks, permissions, and health check. The frontend module owns its navigation entry, routes, screens, and API adapter. The application composition root receives a module list, validates it, and registers enabled modules. Feature packages do not edit a central switch by feature ID.

## Backend boundary

Conceptual Go contract:

```go
type Module interface {
    Descriptor() Descriptor
    RegisterRoutes(RouteRegistrar)
    RegisterStorage(MigrationRegistrar)
    Start(context.Context) error
    Stop(context.Context) error
    Health(context.Context) Health
}
```

The interfaces above are an architectural target, not evidence that the current code already implements them. Platform services—auth, audit, configuration, database access, object storage, and clocks—are injected through narrow interfaces. Modules may publish typed domain events; they do not import another module's concrete store or HTTP handlers.

## Frontend boundary

The UI shell consumes module descriptors. Navigation and routes are derived from the enabled descriptor list. A module exports its route definitions and lazy screen component; adding a module must not require editing the shell navigation or a feature-name switch.

A component framework may provide layout, tables, dialogs, forms, notifications, and accessibility primitives. SpecterInsight-derived visual patterns should be implemented as theme/components on top of that framework, not copied into one-off screen CSS.

## Deliberate limits

- No arbitrary third-party binary plugins in the first release.
- No reflection-based auto-registration or hidden global init side effects.
- No unversioned module manifests.
- No shared catch-all resource table used as fake extensibility.
- No capability advertised unless both backend and frontend descriptors are enabled and their health checks pass.

The current reimplementation does not yet satisfy this contract: capability definitions, route registration, and UI navigation contain hardcoded lists. Refactoring those composition roots is a separate implementation stage after obsolete Operations features are removed.

