BIN     := inkycal
LDFLAGS := -s -w
PI      ?= pi@inkycal.local
ARCH    ?= arm64
# gofmt of the toolchain pinned in go.mod, on the Go source folders (not tmp/ or dist/).
GOFMT   := $(shell go env GOROOT)/bin/gofmt
GODIRS  := cmd internal tools deploy

.PHONY: setup dev test lint format check uitest pictures bench wakebench build-arm64 build-armv7 build-armv6 release deploy

setup:
	go mod download

# Web builder on the offline demo settings; edits go to the copy in tmp/dev, not to tools/wakebench.
# LISTEN=host:port is passed as --listen.
dev:
	mkdir -p tmp/dev
	[ -f tmp/dev/settings.json ] || cp tools/wakebench/settings.json tmp/dev/settings.json
	go run ./cmd/inkycal --mode builder --settings tmp/dev/settings.json --state-dir tmp/dev $(if $(LISTEN),--listen $(LISTEN))

test:
	go vet ./...
	go test ./...

# gofmt, go vet, staticcheck and golangci-lint (.golangci.yml); pinned versions, no install needed.
lint:
	@out=$$($(GOFMT) -l $(GODIRS)) || exit 1; test -z "$$out" || { echo "not gofmt-formatted, run make format:"; echo "$$out"; exit 1; }
	go vet ./...
	go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run ./...

format:
	$(GOFMT) -w $(GODIRS)

# lint, tests, known vulnerabilities (pinned), builder UI tests; CI adds the race and bench runs.
check: lint
	go test ./...
	go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
	node --test internal/builder/ui/*.test.mjs

# The builder in a real browser (needs Playwright, see tools/uitest).
uitest:
	go build -o tmp/uitest/$(BIN) ./cmd/inkycal
	INKYCAL_BIN=tmp/uitest/$(BIN) node --test --test-concurrency=4 tools/uitest/*.test.mjs

# The pictures of docs/images (needs Playwright and ffmpeg); ONLY=drag for one of them.
pictures:
	go test -c -o tmp/pictures/builder.test ./internal/builder
	DEMO=tmp/pictures/builder.test ONLY=$(ONLY) node tools/pictures/take.mjs

# In-process benchmarks of the wake path; compare two runs with benchstat.
bench:
	go test -run '^$$' -bench . -benchmem -count 6 ./internal/app ./internal/render

# Cold start of the working tree against the latest release (BASE=v0.1.2 to pick one).
wakebench:
	go run ./tools/wakebench $(if $(BASE),-base $(BASE)) -n 30

build-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(BIN)-arm64 ./cmd/inkycal

build-armv7:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(BIN)-armv7 ./cmd/inkycal

build-armv6:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(BIN)-armv6 ./cmd/inkycal

# Release assets as deploy/install.sh downloads them.
release: build-arm64 build-armv7 build-armv6
	cd dist && for a in arm64 armv7 armv6; do cp $(BIN)-$$a $(BIN)-linux-$$a; done && sha256sum $(BIN)-linux-* > SHA256SUMS

# make deploy PI=pi@192.168.1.50 ARCH=armv7
deploy: build-$(ARCH)
	scp dist/$(BIN)-$(ARCH) $(PI):/tmp/inkycal
	scp deploy/inkycal-go.service $(PI):/tmp/inkycal-go.service
	ssh $(PI) 'sudo install -m 0755 /tmp/inkycal /usr/local/bin/inkycal && sudo install -m 0644 /tmp/inkycal-go.service /etc/systemd/system/inkycal-go.service && sudo systemctl daemon-reload'
