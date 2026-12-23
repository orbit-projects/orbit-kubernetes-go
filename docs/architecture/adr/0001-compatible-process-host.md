# ADR 0001: Compatible process host boundary

- Status: Accepted
- Date: 2026-12-23
- Decision owners: Orbit maintainers

## Context

The Go provider implements the Orbit process-plugin client protocol and the Kubernetes discovery
capability. Its integration test provides a local fake host and Kubernetes API. Earlier documentation
described Core as the concrete host, but the current Core package contains only the protocol schema
and does not ship a Python process-host runtime.

## Decision

Describe the Go process as a protocol client. A compatible external host owns child process startup,
authentication, configuration, health checks, deadlines, and shutdown. The Go plugin owns
Kubernetes client configuration and discovery behavior. The conformance test remains explicitly
fake-host based.

## Alternatives considered

- Treat the protocol schema as evidence of a Core runtime: rejected because a schema does not
  provide a process supervisor.
- Remove the fake-host integration test: rejected because it still exercises the actual Go process
  protocol and provider against deterministic local services.
- Add process supervision to this provider: rejected because host lifecycle and Kubernetes discovery
  are separate ownership boundaries.

## Consequences

The provider API and process wire protocol do not change. Applications need a compatible host to
launch the executable; Core host interoperability is not established by these tests. No Kubernetes
cluster or live service is required for the default conformance suite.
