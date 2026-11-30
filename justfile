# velomet-core local task runner.
# Host without `just`/`golangci-lint` verifies these targets in CI (Group B).

fmt:
	gofmt -l . && test -z "$(gofmt -l .)"

vet:
	go vet ./...

lint:
	golangci-lint run

test:
	go test ./...

race:
	go test -race ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/velomet ./cmd/velomet

clean:
	rm -rf dist

dev:
	echo "dev target not wired yet; run() lands in Phase 06a" >&2; exit 2
