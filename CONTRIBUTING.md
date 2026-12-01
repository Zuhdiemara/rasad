# Contributing

1. Create a focused branch and include tests for policy or state changes.
2. Run `go test -race ./...`, `go vet ./...` and the dashboard smoke test.
3. Do not weaken classification, residency, evaluation or two-person approval policy in UI code; enforcement belongs on the server.
4. Document measured claims with the environment and limitations.

Pull requests are scanned and reviewed before a signed release is produced.
