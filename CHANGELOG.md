# Changelog

Notable user-facing changes are recorded here.

## Unreleased

- Serialize Kubernetes activation setup and close a newly created transport if client construction fails.
- Reject duplicate activation before creating another API client, preserving the active resolver.
- Remove sibling-checkout instructions from public build and operations guides.
- Make Kubernetes provider shutdown honor its context deadline and retain ownership for cleanup retries.

- Add a Go fake-host conformance test for the process lifecycle and a fake Kubernetes API test for
  EndpointSlice discovery; no Python Core process-host implementation is required.
- Clarify that the process-plugin protocol needs a compatible host supplied by the application and
  that this adapter does not provide process supervision.
- Correct the integration-test guide to identify its local fake process host rather than Core.
