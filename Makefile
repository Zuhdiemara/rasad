.PHONY: test run build container stack verify-audit load
test:
	go test -race ./...
run:
	go run ./cmd/rasad
build:
	CGO_ENABLED=0 go build -trimpath -o bin/rasad ./cmd/rasad
container:
	docker build -t rasad:dev .
stack:
	docker compose up --build
verify-audit:
	go run ./cmd/verify-audit
load:
	go run ./cmd/loadtest -requests 500 -concurrency 25
