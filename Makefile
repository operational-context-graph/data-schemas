
# Makefile for the data-schemas tooling.
#
# The same targets run locally and in CI. The Go tool lives in tools/.

TOOLS_DIR := tools
ARTIFACTS_DIR := artifacts
GEN_DIR := gen
RELEASE_DIR := release

# OCM / GHCR publication.
# COMPONENT is the OCM component name. OCI_REGISTRY is the OCI repository the
# component is pushed to. Both exact values are a team handshake item; override
# on the command line when the team confirms them.
COMPONENT       ?= operational-context-graph/ocg-schema-release
PROVIDER        ?= operational-context-graph
OCI_REGISTRY    ?= ghcr.io
REGISTRY_ORIGIN ?= https://operational-context-graph.dev
SIGN_NAME       ?= ocg-schema-release-sig
# SIGN_KEY is the path to the private signing key. Never commit a key.
SIGN_KEY        ?= $(RELEASE_DIR)/sign.key
CTF_DIR         := $(RELEASE_DIR)/ctf
CV_REF          := ctf::./$(CTF_DIR)//$(COMPONENT):$(VERSION)

.PHONY: help build test vet lint todo validate generate release bundle sign verify publish \
	tidy tidy-check vuln _require-version _require-ocm

help:
	@echo "targets:"
	@echo "  build        compile the tool"
	@echo "  test         run unit tests"
	@echo "  vet          run go vet"
	@echo "  lint         run golangci-lint"
	@echo "  todo         list TODO/FIXME/HACK comments in the tool"
	@echo "  validate     validate every artifact in $(ARTIFACTS_DIR)"
	@echo "  generate     write generated JSON into $(GEN_DIR) (gitignored)"
	@echo "  release      write the release input into $(RELEASE_DIR) (needs VERSION=x.y.z)"
	@echo "  bundle       write the OCM CTF bundle inputs + add the component version (needs VERSION, needs ocm)"
	@echo "  sign         sign the component version (needs VERSION, SIGN_KEY, ocm)"
	@echo "  verify       verify the component signature (needs VERSION, ocm)"
	@echo "  publish      push the signed CTF to $(COMPONENT) (needs VERSION, ocm)"
	@echo "  tidy         run go mod tidy"
	@echo "  tidy-check   fail if go.mod/go.sum are not tidy"
	@echo "  vuln         run govulncheck"

build:
	cd $(TOOLS_DIR) && go build ./...

test:
	cd $(TOOLS_DIR) && go test ./...

vet:
	cd $(TOOLS_DIR) && go vet ./...

lint:
	cd $(TOOLS_DIR) && golangci-lint run

# todo lists TODO/FIXME/HACK comments via an isolated godox config, so the main
# lint target stays a code-quality gate and does not fail on tracked TODOs. The
# target reports the comments and succeeds; godox exits non-zero when it finds
# any, so swallow that exit code.
todo:
	cd $(TOOLS_DIR) && golangci-lint run -c .golangci.godox.yml || true

validate:
	cd $(TOOLS_DIR) && go run . validate ../$(ARTIFACTS_DIR)

generate:
	cd $(TOOLS_DIR) && go run . generate --out ../$(GEN_DIR) ../$(ARTIFACTS_DIR)

release:
	@test -n "$(VERSION)" || { echo "VERSION is required, e.g. make release VERSION=0.1.0"; exit 2; }
	cd $(TOOLS_DIR) && go run . release --schema-version $(VERSION) --out ../$(RELEASE_DIR) ../$(ARTIFACTS_DIR)

# bundle emits the CTF inputs (JCS manifest, release-content tree, constructor)
# then builds the component version with ocm. The component version equals
# VERSION, which equals the manifest schemaVersion.
bundle: _require-version _require-ocm
	cd $(TOOLS_DIR) && go run . bundle \
		--schema-version $(VERSION) \
		--out ../$(RELEASE_DIR) \
		--registry-origin $(REGISTRY_ORIGIN) \
		--component $(COMPONENT) \
		--provider $(PROVIDER) \
		../$(ARTIFACTS_DIR)
	@echo "==> ocm add component-version $(COMPONENT):$(VERSION)"
	rm -rf $(CTF_DIR)
	# Run from the release directory so the constructor's ./schema-release-manifest.json
	# and ./release-content input paths resolve against the files bundle wrote there.
	cd $(RELEASE_DIR) && VERSION=$(VERSION) ocm add component-version \
		--constructor component-constructor.yaml \
		--repository ctf::./ctf

# sign signs the component descriptor using jsonNormalisationV4alpha1 descriptor
# normalization, which the importer trust policy requires.
sign: _require-version _require-ocm
	@test -f "$(SIGN_KEY)" || { echo "SIGN_KEY not found at $(SIGN_KEY); set SIGN_KEY=<path>"; exit 2; }
	@echo "==> ocm sign component-version $(COMPONENT):$(VERSION)"
	ocm sign component-version \
		--signature $(SIGN_NAME) \
		--private-key $(SIGN_KEY) \
		--normalization jsonNormalisationV4alpha1 \
		$(CV_REF)

verify: _require-version _require-ocm
	@echo "==> ocm verify component-version $(COMPONENT):$(VERSION)"
	ocm verify component-version \
		--signature $(SIGN_NAME) \
		$(CV_REF)

# publish pushes the signed CTF to the GHCR OCI registry, then verifies the
# pushed copy. This is the end of the authoring task; the registry imports it.
publish: _require-version _require-ocm
	@echo "==> ocm transfer component-version -> $(OCI_REGISTRY)//$(COMPONENT):$(VERSION)"
	ocm transfer component-version --copy-resources $(CV_REF) $(OCI_REGISTRY)
	ocm verify component-version --signature $(SIGN_NAME) $(OCI_REGISTRY)//$(COMPONENT):$(VERSION)

tidy:
	cd $(TOOLS_DIR) && go mod tidy

tidy-check:
	cd $(TOOLS_DIR) && go mod tidy && git diff --exit-code go.mod go.sum

vuln:
	cd $(TOOLS_DIR) && go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

_require-version:
	@test -n "$(VERSION)" || { echo "VERSION is required, e.g. make $(MAKECMDGOALS) VERSION=0.1.0"; exit 2; }
	@echo "$(VERSION)" | grep -qE '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$$' || { echo "VERSION '$(VERSION)' is not MAJOR.MINOR.PATCH (no leading zeros)"; exit 2; }

_require-ocm:
	@command -v ocm >/dev/null 2>&1 || { echo "ocm CLI not found in PATH; install Open Component Model CLI"; exit 2; }
