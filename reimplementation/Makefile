GO ?= go
VERSION ?= 7.0.0-lab
DIST ?= dist
SOAK_DURATION ?= 4h
BEACON_LDFLAGS = -s -w -buildid= -X main.buildVersion=$(VERSION)
WINDOWS_BEACON_LDFLAGS = $(BEACON_LDFLAGS) -H=windowsgui

.PHONY: beacon-build beacon-template sbom checksums sign verify-fresh verify-reproducible verify-template-reproducible integration-binary soak clean

beacon-build:
	mkdir -p $(DIST)
	CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=false -ldflags "$(BEACON_LDFLAGS)" -o $(DIST)/specter-beacon ./cmd/beacon

beacon-template:
	mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -buildvcs=false -ldflags "$(WINDOWS_BEACON_LDFLAGS)" -o $(DIST)/specter-beacon-windows-amd64.exe ./cmd/beacon

sbom:
	mkdir -p $(DIST)
	python3 tools/generate_sbom.py --version $(VERSION) --output $(DIST)/specter-beacon.spdx.json

checksums:
	cd $(DIST) && sha256sum specter-beacon-windows-amd64.exe > SHA256SUMS

sign:
	test -n "$(COSIGN_PRIVATE_KEY)"
	cosign sign-blob --yes --key env://COSIGN_PRIVATE_KEY --output-signature $(DIST)/SHA256SUMS.sig $(DIST)/SHA256SUMS

verify-fresh: beacon-build
	$(DIST)/specter-beacon -h >/dev/null

verify-reproducible:
	mkdir -p $(DIST)
	CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=false -ldflags "$(BEACON_LDFLAGS)" -o $(DIST)/.repro-a ./cmd/beacon
	CGO_ENABLED=0 $(GO) build -trimpath -buildvcs=false -ldflags "$(BEACON_LDFLAGS)" -o $(DIST)/.repro-b ./cmd/beacon
	cmp $(DIST)/.repro-a $(DIST)/.repro-b
	find $(DIST) -maxdepth 1 -type f -name '.repro-*' -delete

verify-template-reproducible:
	mkdir -p $(DIST)/.template-a $(DIST)/.template-b
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -buildvcs=false -ldflags "$(WINDOWS_BEACON_LDFLAGS)" -o $(DIST)/.template-a/specter-beacon-windows-amd64.exe ./cmd/beacon
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -trimpath -buildvcs=false -ldflags "$(WINDOWS_BEACON_LDFLAGS)" -o $(DIST)/.template-b/specter-beacon-windows-amd64.exe ./cmd/beacon
	cmp $(DIST)/.template-a/specter-beacon-windows-amd64.exe $(DIST)/.template-b/specter-beacon-windows-amd64.exe
	find $(DIST)/.template-a $(DIST)/.template-b -type f -delete
	rmdir $(DIST)/.template-a $(DIST)/.template-b

integration-binary: beacon-build
	$(GO) run ./tests/beacon_binary_integration.go -binary $(DIST)/specter-beacon -version $(VERSION)

soak:
	SPECTER_TEST_TIMEOUT=0 docker compose --profile test run --build --rm -e SPECTER_SOAK_DURATION=$(SOAK_DURATION) gateway-test

clean:
	find $(DIST) -maxdepth 1 -type f -name 'specter-beacon*' -delete
	find $(DIST) -maxdepth 1 -type f -name 'SHA256SUMS*' -delete
