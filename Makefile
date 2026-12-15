BIN     := inkycal
LDFLAGS := -s -w
PI      ?= pi@inkycal.local
ARCH    ?= arm64
# Tracked and new Go files, without ignored ones (tmp/, dist/).
GOFILES  = $(shell git ls-files -co --exclude-standard '*.go')

.PHONY: setup dev test lint format check bench wakebench build-arm64 build-armv7 build-armv6 release deploy

setup:
	go mod download

# Web builder on the offline demo settings; edits go to the copy in tmp/dev, not to tools/wakebench.
dev:
	mkdir -p tmp/dev
	[ -f tmp/dev/settings.json ] || cp tools/wakebench/settings.json tmp/dev/settings.json
	go run ./cmd/inkycal --mode builder --settings tmp/dev/settings.json --state-dir tmp/dev

test:
	go vet ./...
	go test ./...

# gofmt + static analysis (pinned tool version, no install needed).
lint:
	@test -z "$$(gofmt -l $(GOFILES))" || { echo "not gofmt-formatted, run make format:"; gofmt -l $(GOFILES); exit 1; }
	go vet ./...
	go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...

format:
	gofmt -w $(GOFILES)

# Everything CI runs: tests, lint, known vulnerabilities (pinned), builder UI tests.
check: test lint
	go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
	node --test internal/builder/ui/*.test.mjs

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
