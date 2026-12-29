# Orbit Kubernetes Go: development

Use the checks for each language manifest present in this repository:

### Go package

```bash
make test
make vet
make build
make integration
gofmt -d $(git ls-files '*.go')
```

The adapter depends on the `orbit-discovery-go` module. Ensure the version declared in `go.mod` is
available from the Go module source configured for your environment.

`make integration` runs the Go plugin protocol against a local fake process host and a fake
Kubernetes API. It validates authentication, activation, discovery resolution, deactivation, and
shutdown. The test does not launch or interoperate with a Core process host, and it does not require
Python Core or a Kubernetes cluster.

Optional SDKs and live-service tests are described by the package README. Do not run an opt-in live test against a shared or production service unless its own documentation explicitly supports that use.

## Contribution expectations

Add focused regression coverage for behavior changes. Update the README and relevant guide when a contract, configuration option, security property, lifecycle rule, or operational assumption changes. Report the exact versions and services exercised; local checks do not imply hosted CI or release validation.
