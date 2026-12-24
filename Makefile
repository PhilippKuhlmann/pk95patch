# PK95 Patch – development and release helpers.
#   make test | vet | fmt | check | vuln | build | agents | demo | docker

GO        ?= go
VERSION   ?= $(patsubst v%,%,$(shell git describe --tags --always --dirty 2>/dev/null || echo dev))
LDFLAGS   := -s -w -X main.version=$(VERSION)
IMAGE     ?= ghcr.io/philippkuhlmann/pk95patch
PLATFORMS ?= linux/amd64,linux/arm64
DOCKER_FLAGS ?=

.PHONY: all test vet fmt check vuln build agents release demo docker clean

all: check test build agents

test:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...
	GOOS=windows $(GO) vet ./cmd/... ./internal/agent/

fmt:
	gofmt -w .

# What CI checks besides the tests; the agent is vetted for Linux too.
check: vet
	GOOS=linux $(GO) vet ./...
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "not gofmt-formatted:"; echo "$$files"; exit 1; fi
	@for f in web/*.js; do node --check "$$f" || exit 1; done
	@for f in internal/hostscript/*.sh deploy/*.sh; do sh -n "$$f" || exit 1; done

# Known vulnerabilities that the code really reaches, in the modules and in Go itself. The release
# is built on the developer machine: go.mod (toolchain) and this check keep an old Go out of it.
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0
vuln:
	GOBIN="$(CURDIR)/dist" $(GO) install $(GOVULNCHECK)
	GOOS=linux dist/govulncheck ./...
	GOOS=windows dist/govulncheck ./cmd/... ./internal/agent/

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o pk95patch .

agents:
	@mkdir -p dist/agents
	@set -e; for arch in amd64 arm64; do \
		echo "dist/agents/pk95patch-agent-linux-$$arch ($(VERSION))"; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch $(GO) build -trimpath -ldflags "$(LDFLAGS)" \
			-o dist/agents/pk95patch-agent-linux-$$arch ./cmd/pk95patch-agent; \
		echo "dist/agents/pk95patch-agent-windows-$$arch.exe ($(VERSION))"; \
		CGO_ENABLED=0 GOOS=windows GOARCH=$$arch $(GO) build -trimpath -ldflags "$(LDFLAGS)" \
			-o dist/agents/pk95patch-agent-windows-$$arch.exe ./cmd/pk95patch-agent; \
	done

# Signed release for the self-update: make release VERSION=0.1.34 NOTES=notes.md → dist/release/.
# The key stays on the developer machine (pk95patch-release keygen); publishing is a separate step.
RELEASE_KEY ?= $(HOME)/.config/pk95patch/release.key
release: check vuln test
	@echo "$(VERSION)" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$$' || { echo "VERSION=X.Y.Z is missing"; exit 1; }
	rm -rf dist/release
	$(MAKE) agents VERSION=$(VERSION)
	mkdir -p dist/release
	cp dist/agents/pk95patch-agent-* dist/release/
	@set -e; for arch in amd64 arm64; do \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$arch $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/release/pk95patch-linux-$$arch .; \
	done
	cp deploy/install.sh dist/release/
	$(GO) run ./cmd/pk95patch-release sign -version $(VERSION) -key "$(RELEASE_KEY)" $(if $(NOTES),-notes "$(NOTES)") dist/release
	@ls -l dist/release

# Demo with simulated hosts: http://127.0.0.1:18098 (setup code in data/demo/setup-code).
demo: agents
	@mkdir -p data/demo
	PK95PATCH_DEMO=1 PK95PATCH_NO_TLS=1 PK95PATCH_LISTEN=127.0.0.1:18098 PK95PATCH_DATA_DIR=data/demo \
	PK95PATCH_AGENT_DIR=dist/agents $(GO) run -ldflags "-X main.version=$(VERSION)" .

docker:
	docker buildx build --platform $(PLATFORMS) --build-arg VERSION=$(VERSION) -t $(IMAGE):$(VERSION) $(DOCKER_FLAGS) .

clean:
	rm -rf dist pk95patch pk95patch-agent
