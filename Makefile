GO ?= CGO_ENABLED=0 go
GO_TEST ?= CGO_ENABLED=1 go
GRYPE ?= grype

BIN_DIR = $(shell pwd)/bin
PLATFORMS = freebsd/amd64 freebsd/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64

clean:
	@rm -rf ${BIN_DIR}
	@$(GO) clean -testcache

dependencies:
	$(GO) mod download

checkstyle:
	golangci-lint run

checkstyle-fix:
	golangci-lint run --fix

test:
	$(GO_TEST) test -race -shuffle on ./...

test-coverage:
	@mkdir -p ${BIN_DIR}
	$(GO_TEST) test -race -shuffle on -coverprofile ${BIN_DIR}/coverage.out ./...
	$(GO) tool cover -func=${BIN_DIR}/coverage.out

scan:
	@NO_COLOR=1 $(GRYPE) -q -o table --file bin/grype.txt --fail-on critical bin/ || true
	@cat ./bin/grype.txt

security:
	govulncheck ./... || true

build:
	$(GO) build -trimpath -ldflags="-s -w" -o ${BIN_DIR}/versync .

build-all:
	@for p in $(PLATFORMS); do \
		echo "build $$p"; \
		GOOS=$${p%/*} GOARCH=$${p#*/} $(GO) build -trimpath -ldflags="-s -w" -o ${BIN_DIR}/versync-$${p%/*}-$${p#*/} . || exit 1; \
	done
