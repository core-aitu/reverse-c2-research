# Research Transport

Isolated transport research and validation module.

## Implemented
- HTTP health endpoint
- HTTP loopback integration test
- HTTPS loopback integration test
- Race detector validation

## Scope
The module is independent of the agent gateway.
No remote command execution or implant communication.

## Validation
go test -race -cover ./internal/researchtransport/...
go vet ./internal/researchtransport/...
