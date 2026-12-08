GO ?= go
PACKAGES ?= ./...
BENCH ?= .
BENCHTIME ?= 5s
COUNT ?= 5

LIMACTL ?= limactl
LIMA_INSTANCE_PREFIX ?= facts
LIMA_GO_VERSION ?= $(shell awk '$$1 == "go" {print $$2; exit}' go.mod)
LIMA_GO_SERIES ?= 1.26
LIMA_GOARCH ?= arm64
LIMA_CPUS ?= 6
LIMA_MEMORY ?= 10
LIMA_DISK ?= 80

LIMA_DEV_TEMPLATE ?= ubuntu-lts
LIMA_DEV_INSTANCE ?= $(LIMA_INSTANCE_PREFIX)-dev
LIMA_DOCKER_INSTANCE ?= $(LIMA_INSTANCE_PREFIX)-docker
LIMA_FREEBSD_INSTANCE ?= $(LIMA_INSTANCE_PREFIX)-freebsd
LOCAL_OPENBSD_ARM64_SSH ?= .local/bsd-vms/ssh-openbsd.sh
LOCAL_NETBSD_ARM64_SSH ?= .local/bsd-vms/ssh-netbsd.sh
LOCAL_FREEBSD_AMD64_SSH ?=
LOCAL_OPENBSD_AMD64_SSH ?=
LOCAL_NETBSD_AMD64_SSH ?=
LOCAL_DRAGONFLY_AMD64_SSH ?=
LOCAL_ILLUMOS_AMD64_SSH ?=
LOCAL_OPENBSD_SSH ?= $(LOCAL_OPENBSD_ARM64_SSH)
LOCAL_NETBSD_SSH ?= $(LOCAL_NETBSD_ARM64_SSH)

LIMA_DEV_FLAGS ?= --vm-type=vz --rosetta --mount-writable --cpus $(LIMA_CPUS) --memory $(LIMA_MEMORY) --disk $(LIMA_DISK)
LIMA_DOCKER_FLAGS ?= --vm-type=vz --rosetta --mount-writable --cpus $(LIMA_CPUS) --memory $(LIMA_MEMORY) --disk $(LIMA_DISK)
LIMA_LINUX_VM_FLAGS ?= --vm-type=vz --mount-writable --cpus 2 --memory 4 --disk 40
LIMA_LINUX_PLAIN_FLAVORS ?= opensuse oraclelinux rocky almalinux
LIMA_FREEBSD_FLAGS ?= --mount-none --cpus 2 --memory 4 --disk 40

LIMA_GO_CONTAINER_IMAGES ?= golang:1.26-bookworm golang:1.26-alpine
LIMA_DISTRO_IMAGES ?= debian:12-slim ubuntu:24.04 archlinux:latest oraclelinux:9
LIMA_LINUX_FLAVORS ?= ubuntu-lts debian fedora opensuse oraclelinux rocky almalinux alpine archlinux
CROSS_TARGETS ?= linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 freebsd/amd64 freebsd/arm freebsd/arm64 openbsd/amd64 openbsd/arm openbsd/arm64 netbsd/amd64 netbsd/arm netbsd/arm64 dragonfly/amd64 illumos/amd64 plan9/amd64

LIMA_LINUX_BINARY ?= dist/facts-linux-$(LIMA_GOARCH)
LIMA_FREEBSD_BINARY ?= dist/facts-freebsd-$(LIMA_GOARCH)
LOCAL_OPENBSD_BINARY ?= dist/facts-openbsd-$(LIMA_GOARCH)
LOCAL_NETBSD_BINARY ?= dist/facts-netbsd-$(LIMA_GOARCH)
LOCAL_FREEBSD_AMD64_BINARY ?= dist/facts-freebsd-amd64
LOCAL_OPENBSD_AMD64_BINARY ?= dist/facts-openbsd-amd64
LOCAL_NETBSD_AMD64_BINARY ?= dist/facts-netbsd-amd64
LOCAL_DRAGONFLY_AMD64_BINARY ?= dist/facts-dragonfly-amd64
LOCAL_ILLUMOS_AMD64_BINARY ?= dist/facts-illumos-amd64

# VERSION is the exact git tag at HEAD (release builds); dev builds with no tag
# at HEAD fall back to dev-<short-commit>. Override with `make VERSION=...`.
VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null || echo "dev-$$(git rev-parse --short HEAD 2>/dev/null || echo unknown)")
LDFLAGS ?= -X github.com/ncode/facts/internal/engine.Version=$(VERSION)
PREFIX ?= /usr/local
DESTDIR ?=
DIST_DIR ?= dist
DIST_TARGETS ?= linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64 freebsd/amd64 freebsd/arm freebsd/arm64 openbsd/amd64 openbsd/arm openbsd/arm64 netbsd/amd64 netbsd/arm netbsd/arm64 dragonfly/amd64 illumos/amd64
SHA256 := $(shell command -v sha256sum >/dev/null 2>&1 && echo "sha256sum" || echo "shasum -a 256")

.PHONY: test race bench bench-stable build clean dist install docs
.PHONY: lima-help lima-all lima-ci lima-dev-start lima-dev-bootstrap lima-dev-checks lima-dev-test
.PHONY: lima-build-linux-binary lima-cross-compile lima-docker-start lima-docker-go-containers
.PHONY: lima-docker-build-amd64 lima-docker-distro-facts lima-docker-workloads
.PHONY: lima-linux-flavors lima-linux-flavor-smoke lima-build-freebsd-binary lima-freebsd-start
.PHONY: lima-freebsd-smoke lima-stop
.PHONY: local-build-openbsd-binary local-build-netbsd-binary local-openbsd-smoke local-netbsd-smoke local-bsd-smoke
.PHONY: local-build-freebsd-amd64-binary local-build-openbsd-amd64-binary local-build-netbsd-amd64-binary
.PHONY: local-build-dragonfly-amd64-binary local-build-illumos-amd64-binary
.PHONY: local-freebsd-amd64-smoke local-openbsd-amd64-smoke local-netbsd-amd64-smoke
.PHONY: local-dragonfly-amd64-smoke local-illumos-amd64-smoke local-amd64-bsd-smoke local-candidate-smoke

test:
	$(GO) test $(PACKAGES)

race:
	$(GO) test -race $(PACKAGES)

bench:
	$(GO) test -run '^$$' -bench '$(BENCH)' -benchmem $(PACKAGES)

bench-stable:
	$(GO) test -run '^$$' -bench '$(BENCH)' -benchtime $(BENCHTIME) -count $(COUNT) -benchmem $(PACKAGES)

build:
	$(GO) build -ldflags '$(LDFLAGS)' -o facts ./cmd/facts

docs:
	$(GO) run ./tools/supportedfacts

dist clean: export release_dir = $(DIST_DIR)
dist clean: export release_version = $(VERSION)

# Only the process that creates the lock may release it. After a hard kill,
# verify the writer has stopped before manually removing the empty directory.
lock_release_dir = lock="$$release_dir/.facts-release.lock"; \
	mkdir -- "$$lock" || { echo "Cannot lock release output directory" >&2; exit 1; }; \
	trap 'rmdir -- "$$lock"' 0; trap 'exit 1' HUP INT TERM

# dist builds checksummed release archives facts-$(VERSION)-<os>-<arch> for
# every supported os/arch pair. The version is embedded in the binary
# (internal/engine.Version) and reported by `facts --version`.
dist:
	@set -e; \
	test -n "$(strip $(DIST_TARGETS))" || { echo "DIST_TARGETS is empty" >&2; exit 1; }; \
	mkdir -p -- "$$release_dir"; \
	$(lock_release_dir); \
	rm -f "$$release_dir/SHA256SUMS"; \
	set --; \
	for target in $(sort $(DIST_TARGETS)); do \
		goos=$${target%/*}; goarch=$${target#*/}; \
		name="facts-$$release_version-$$goos-$$goarch"; \
		bin=facts; \
		if [ "$$goos" = windows ]; then bin=facts.exe; fi; \
		staging="$$release_dir/$$name"; \
		rm -rf "$$staging"; \
		mkdir -p "$$staging"; \
		echo "building $$name"; \
		CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch $(GO) build -trimpath -ldflags '$(LDFLAGS)' -o "$$staging/$$bin" ./cmd/facts; \
		if [ "$$goos" = windows ]; then \
			archive="$$name.zip"; \
			rm -f "$$release_dir/$$archive"; \
			(cd "$$release_dir" && zip -q -r "$$archive" "$$name"); \
		else \
			archive="$$name.tar.gz"; \
			tar -czf "$$release_dir/$$archive" -C "$$release_dir" "$$name"; \
		fi; \
		set -- "$$@" "$$archive"; \
		rm -rf "$$staging"; \
	done; \
	(cd "$$release_dir"; \
		manifest=$$(mktemp .SHA256SUMS.XXXXXXXX); \
		trap 'rm -f "$$manifest"' 0; \
		$(SHA256) "$$@" > "$$manifest"; \
		mv "$$manifest" SHA256SUMS); \
	cat "$$release_dir/SHA256SUMS"

# install builds the host binary and installs it under PREFIX (default
# /usr/local), honoring DESTDIR for staged installs.
install: build
	install -d "$(DESTDIR)$(PREFIX)/bin"
	install -m 0755 facts "$(DESTDIR)$(PREFIX)/bin/facts"

clean:
	@set -e; \
	test -n "$$release_dir"; \
	if [ -d "$$release_dir" ]; then \
		$(lock_release_dir); \
		rm -rf -- "$$release_dir/facts-$$release_version-"* "$$release_dir/SHA256SUMS"; \
	fi; \
	rm -f facts

lima-help:
	@printf '%s\n' 'Lima targets:'
	@printf '%s\n' '  make lima-ci              # Linux VM checks/tests + Docker workload matrix + cross compile'
	@printf '%s\n' '  make lima-all             # lima-ci + per-distro Linux VM smoke + FreeBSD smoke'
	@printf '%s\n' '  make lima-dev-test        # Go checks, tests, race, build, and CLI smoke in Ubuntu Lima'
	@printf '%s\n' '  make lima-docker-workloads# CI-like Go container and Linux distro fact smoke tests'
	@printf '%s\n' '  make lima-linux-flavors   # Smoke the built Linux CLI in each Lima Linux flavor'
	@printf '%s\n' '  make lima-freebsd-smoke   # Copy-built FreeBSD binary into Lima FreeBSD and smoke it'
	@printf '%s\n' '  make local-bsd-smoke      # Smoke arm64 OpenBSD + NetBSD using .local/bsd-vms SSH wrappers'
	@printf '%s\n' '  make local-amd64-bsd-smoke# Smoke amd64 FreeBSD/OpenBSD/NetBSD using LOCAL_*_AMD64_SSH wrappers'
	@printf '%s\n' '  make local-candidate-smoke# Smoke DragonFly + illumos using LOCAL_*_AMD64_SSH wrappers'
	@printf '%s\n' 'Set LIMA_KEEP_RUNNING=1 to leave flavor/FreeBSD VMs running after smoke tests.'

lima-all: lima-ci lima-linux-flavors lima-freebsd-smoke

lima-ci: lima-dev-checks lima-dev-test lima-docker-workloads lima-cross-compile

lima-dev-start:
	@if $(LIMACTL) list --format '{{.Name}}' | grep -qx '$(LIMA_DEV_INSTANCE)'; then \
		$(LIMACTL) start '$(LIMA_DEV_INSTANCE)'; \
	else \
		$(LIMACTL) start 'template:$(LIMA_DEV_TEMPLATE)' --name '$(LIMA_DEV_INSTANCE)' $(LIMA_DEV_FLAGS); \
	fi

lima-dev-bootstrap: lima-dev-start
	$(LIMACTL) shell '$(LIMA_DEV_INSTANCE)' -- bash -lc 'set -eu; \
		if command -v apt-get >/dev/null 2>&1; then \
			sudo apt-get update; \
			sudo env DEBIAN_FRONTEND=noninteractive apt-get install -y ca-certificates curl git make; \
		fi; \
		arch="$$(uname -m)"; \
		case "$$arch" in \
			aarch64|arm64) goarch=arm64 ;; \
			x86_64|amd64) goarch=amd64 ;; \
			*) echo "unsupported Linux VM arch: $$arch" >&2; exit 1 ;; \
		esac; \
		go_ok=0; \
		if command -v go >/dev/null 2>&1; then \
			go_version="$$(go env GOVERSION)"; \
			case "$$go_version" in \
				go$(LIMA_GO_SERIES).*) \
					if printf "%s\n" "go$(LIMA_GO_VERSION)" "$$go_version" | sort -V -C; then \
						printf "%s\n" "$$go_version"; go_ok=1; \
					fi ;; \
			esac; \
		fi; \
		if [ "$$go_ok" = 1 ]; then \
			:; \
		else \
			tmp="$$(mktemp -d)"; \
			curl -fsSL "https://go.dev/dl/go$(LIMA_GO_VERSION).linux-$$goarch.tar.gz" -o "$$tmp/go.tgz"; \
			sudo rm -rf /usr/local/go; \
			sudo tar -C /usr/local -xzf "$$tmp/go.tgz"; \
			sudo ln -sf /usr/local/go/bin/go /usr/local/bin/go; \
			sudo ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt; \
			rm -rf "$$tmp"; \
			go version; \
		fi'

lima-dev-checks: lima-dev-bootstrap
	$(LIMACTL) shell '$(LIMA_DEV_INSTANCE)' -- bash -lc 'set -eu; \
		cd "$(CURDIR)"; \
		files="$$(gofmt -l $$(git ls-files "*.go"))"; \
		if [ -n "$$files" ]; then \
			printf "The following Go files need gofmt:\n%s\n" "$$files"; \
			exit 1; \
		fi; \
		go mod tidy; \
		git diff --exit-code -- go.mod go.sum; \
		go vet ./...'

lima-dev-test: lima-dev-bootstrap
	$(LIMACTL) shell '$(LIMA_DEV_INSTANCE)' -- bash -lc 'set -eu; \
		cd "$(CURDIR)"; \
		export GOCACHE="$${HOME}/.cache/go-build"; \
		export GOMODCACHE="$${HOME}/.cache/go-mod"; \
		mkdir -p "$$GOCACHE" "$$GOMODCACHE"; \
		make test; \
		make race; \
		make build; \
		./facts --json os.name kernel.name virtual'

lima-build-linux-binary: lima-dev-bootstrap
	$(LIMACTL) shell '$(LIMA_DEV_INSTANCE)' -- bash -lc 'set -eu; \
		cd "$(CURDIR)"; \
		mkdir -p dist; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$(LIMA_GOARCH) go build -o "$(LIMA_LINUX_BINARY)" ./cmd/facts'

lima-cross-compile: lima-dev-bootstrap
	@for target in $(CROSS_TARGETS); do \
		goos=$${target%/*}; \
		goarch=$${target#*/}; \
		echo "==> cross compile $$goos/$$goarch"; \
		$(LIMACTL) shell '$(LIMA_DEV_INSTANCE)' -- bash -lc "set -eu; cd '$(CURDIR)'; CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch go build ./..." || exit $$?; \
	done

lima-docker-start:
	@if $(LIMACTL) list --format '{{.Name}}' | grep -qx '$(LIMA_DOCKER_INSTANCE)'; then \
		$(LIMACTL) start '$(LIMA_DOCKER_INSTANCE)'; \
	else \
		$(LIMACTL) start template:docker --name '$(LIMA_DOCKER_INSTANCE)' $(LIMA_DOCKER_FLAGS); \
	fi

lima-docker-go-containers: lima-docker-start
	@for image in $(LIMA_GO_CONTAINER_IMAGES); do \
		echo "==> Go workload container $$image"; \
		$(LIMACTL) shell '$(LIMA_DOCKER_INSTANCE)' -- sh -lc "set -eu; cd '$(CURDIR)'; docker run --rm -e CI=true -v \"\$$PWD:/workspace\" -w /workspace $$image sh -c 'go test ./... && go run ./cmd/facts --json os.name kernel.name virtual'" || exit $$?; \
	done

lima-docker-build-amd64: lima-docker-start
	$(LIMACTL) shell '$(LIMA_DOCKER_INSTANCE)' -- sh -lc "set -eu; \
		cd '$(CURDIR)'; \
		mkdir -p dist; \
		docker run --rm -e CI=true -v \"\$$PWD:/workspace\" -w /workspace golang:1.26-bookworm \
			sh -c 'CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/facts-linux-amd64 ./cmd/facts'"

lima-docker-distro-facts: lima-docker-build-amd64
	@for image in $(LIMA_DISTRO_IMAGES); do \
		case "$$image" in \
			debian:*) expected_id=debian ;; \
			ubuntu:*) expected_id=ubuntu ;; \
			archlinux:*) expected_id=arch ;; \
			oraclelinux:*) expected_id=ol ;; \
			*) echo "missing expected os.distro.id for $$image" >&2; exit 2 ;; \
		esac; \
		echo "==> distro fact smoke $$image"; \
		$(LIMACTL) shell '$(LIMA_DOCKER_INSTANCE)' -- sh -lc "set -eu; cd '$(CURDIR)'; out=\$$(docker run --rm --platform linux/amd64 -e CI=true -v \"\$$PWD/dist/facts-linux-amd64:/usr/local/bin/facts:ro\" $$image /usr/local/bin/facts --json os.name os.family os.distro.id os.distro.description kernel.name virtual); printf '%s\n' \"\$$out\"; printf '%s\n' \"\$$out\" | grep -Eq '\"kernel.name\"[[:space:]]*:[[:space:]]*\"Linux\"'; printf '%s\n' \"\$$out\" | grep -Eq '\"os.distro.id\"[[:space:]]*:[[:space:]]*\"$$expected_id\"'" || exit $$?; \
	done

lima-docker-workloads: lima-docker-go-containers lima-docker-distro-facts

lima-linux-flavors: lima-build-linux-binary
	@for flavor in $(LIMA_LINUX_FLAVORS); do \
		$(MAKE) lima-linux-flavor-smoke LIMA_FLAVOR=$$flavor LIMA_SKIP_BUILD=1 || exit $$?; \
	done

lima-linux-flavor-smoke: $(if $(LIMA_SKIP_BUILD),,lima-build-linux-binary)
	@test -n "$(LIMA_FLAVOR)" || (echo "set LIMA_FLAVOR=<template>, e.g. ubuntu-lts" >&2; exit 2)
	@set -e; \
		instance="$(LIMA_INSTANCE_PREFIX)-linux-$$(printf '%s' '$(LIMA_FLAVOR)' | tr '/:' '--')"; \
		flags="$(LIMA_LINUX_VM_FLAGS)"; \
		case " $(LIMA_LINUX_PLAIN_FLAVORS) " in \
			*" $(LIMA_FLAVOR) "*) flags="--plain $$flags" ;; \
		esac; \
		cleanup() { \
			if [ "$(LIMA_KEEP_RUNNING)" != "1" ]; then \
				$(LIMACTL) stop "$$instance" >/dev/null 2>&1 || true; \
			fi; \
		}; \
		trap cleanup EXIT; \
		if $(LIMACTL) list --format '{{.Name}}' | grep -qx "$$instance"; then \
			$(LIMACTL) start "$$instance"; \
		else \
			$(LIMACTL) start "template:$(LIMA_FLAVOR)" --name "$$instance" $$flags; \
		fi; \
		echo "==> Lima Linux flavor smoke $(LIMA_FLAVOR) ($$instance)"; \
		$(LIMACTL) shell "$$instance" -- sh -c 'cat > /tmp/facts' < '$(LIMA_LINUX_BINARY)'; \
		$(LIMACTL) shell "$$instance" -- chmod +x /tmp/facts; \
		$(LIMACTL) shell "$$instance" -- /tmp/facts --json os.name os.family os.distro.id kernel.name virtual

lima-build-freebsd-binary: lima-dev-bootstrap
	$(LIMACTL) shell '$(LIMA_DEV_INSTANCE)' -- bash -lc 'set -eu; \
		cd "$(CURDIR)"; \
		mkdir -p dist; \
		CGO_ENABLED=0 GOOS=freebsd GOARCH=$(LIMA_GOARCH) go build -o "$(LIMA_FREEBSD_BINARY)" ./cmd/facts'

lima-freebsd-start:
	@if $(LIMACTL) list --format '{{.Name}}' | grep -qx '$(LIMA_FREEBSD_INSTANCE)'; then \
		$(LIMACTL) start '$(LIMA_FREEBSD_INSTANCE)'; \
	else \
		$(LIMACTL) start template:freebsd --name '$(LIMA_FREEBSD_INSTANCE)' $(LIMA_FREEBSD_FLAGS); \
	fi

lima-freebsd-smoke: lima-build-freebsd-binary lima-freebsd-start
	@set -e; \
		if [ "$(LIMA_KEEP_RUNNING)" != "1" ]; then \
			trap '$(LIMACTL) stop "$(LIMA_FREEBSD_INSTANCE)" >/dev/null 2>&1 || true' EXIT; \
		fi; \
		$(LIMACTL) copy '$(LIMA_FREEBSD_BINARY)' '$(LIMA_FREEBSD_INSTANCE):/tmp/facts'; \
		$(LIMACTL) copy tools/freebsd-release-gate.sh '$(LIMA_FREEBSD_INSTANCE):/tmp/freebsd-release-gate.sh'; \
		$(LIMACTL) shell '$(LIMA_FREEBSD_INSTANCE)' -- chmod +x /tmp/facts; \
		$(LIMACTL) shell '$(LIMA_FREEBSD_INSTANCE)' -- sh /tmp/freebsd-release-gate.sh /tmp/facts

local-build-openbsd-binary:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=openbsd GOARCH=$(LIMA_GOARCH) $(GO) build -o "$(LOCAL_OPENBSD_BINARY)" ./cmd/facts

local-build-netbsd-binary:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=netbsd GOARCH=$(LIMA_GOARCH) $(GO) build -o "$(LOCAL_NETBSD_BINARY)" ./cmd/facts

local-build-freebsd-amd64-binary:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 $(GO) build -o "$(LOCAL_FREEBSD_AMD64_BINARY)" ./cmd/facts

local-build-openbsd-amd64-binary:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=openbsd GOARCH=amd64 $(GO) build -o "$(LOCAL_OPENBSD_AMD64_BINARY)" ./cmd/facts

local-build-netbsd-amd64-binary:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=netbsd GOARCH=amd64 $(GO) build -o "$(LOCAL_NETBSD_AMD64_BINARY)" ./cmd/facts

local-build-dragonfly-amd64-binary:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=dragonfly GOARCH=amd64 $(GO) build -o "$(LOCAL_DRAGONFLY_AMD64_BINARY)" ./cmd/facts

local-build-illumos-amd64-binary:
	@mkdir -p dist
	CGO_ENABLED=0 GOOS=illumos GOARCH=amd64 $(GO) build -o "$(LOCAL_ILLUMOS_AMD64_BINARY)" ./cmd/facts

local-openbsd-smoke: local-build-openbsd-binary
	@test -x "$(LOCAL_OPENBSD_SSH)" || (echo "missing $(LOCAL_OPENBSD_SSH); start/provision .local/bsd-vms first" >&2; exit 2)
	@set -e; \
		tmp="$$( $(LOCAL_OPENBSD_SSH) mktemp -d )"; \
		case "$$tmp" in /*[!A-Za-z0-9._/-]*|"") echo "remote mktemp returned invalid path: $$tmp" >&2; exit 2 ;; /*) ;; *) echo "remote mktemp returned non-absolute path: $$tmp" >&2; exit 2 ;; esac; \
		cleanup() { $(LOCAL_OPENBSD_SSH) rm -rf "$$tmp"; }; \
		trap cleanup EXIT; \
		$(LOCAL_OPENBSD_SSH) "cat > $$tmp/facts" < "$(LOCAL_OPENBSD_BINARY)"; \
		$(LOCAL_OPENBSD_SSH) "cat > $$tmp/openbsd-release-gate.sh" < tools/openbsd-release-gate.sh; \
		$(LOCAL_OPENBSD_SSH) chmod +x "$$tmp/facts" "$$tmp/openbsd-release-gate.sh"; \
		$(LOCAL_OPENBSD_SSH) sudo -n sh "$$tmp/openbsd-release-gate.sh" "$$tmp/facts"

local-netbsd-smoke: local-build-netbsd-binary
	@test -x "$(LOCAL_NETBSD_SSH)" || (echo "missing $(LOCAL_NETBSD_SSH); start/provision .local/bsd-vms first" >&2; exit 2)
	@set -e; \
		tmp="$$( $(LOCAL_NETBSD_SSH) mktemp -d )"; \
		case "$$tmp" in /*[!A-Za-z0-9._/-]*|"") echo "remote mktemp returned invalid path: $$tmp" >&2; exit 2 ;; /*) ;; *) echo "remote mktemp returned non-absolute path: $$tmp" >&2; exit 2 ;; esac; \
		cleanup() { $(LOCAL_NETBSD_SSH) rm -rf "$$tmp"; }; \
		trap cleanup EXIT; \
		$(LOCAL_NETBSD_SSH) "cat > $$tmp/facts" < "$(LOCAL_NETBSD_BINARY)"; \
		$(LOCAL_NETBSD_SSH) "cat > $$tmp/netbsd-release-gate.sh" < tools/netbsd-release-gate.sh; \
		$(LOCAL_NETBSD_SSH) chmod +x "$$tmp/facts" "$$tmp/netbsd-release-gate.sh"; \
		$(LOCAL_NETBSD_SSH) sudo -n sh "$$tmp/netbsd-release-gate.sh" "$$tmp/facts"

local-bsd-smoke: local-openbsd-smoke local-netbsd-smoke

local-freebsd-amd64-smoke: local-build-freebsd-amd64-binary
	@test -x "$(LOCAL_FREEBSD_AMD64_SSH)" || (echo "missing executable $(LOCAL_FREEBSD_AMD64_SSH); set LOCAL_FREEBSD_AMD64_SSH to an untracked SSH wrapper" >&2; exit 2)
	@set -e; \
		tmp="$$( $(LOCAL_FREEBSD_AMD64_SSH) mktemp -d )"; \
		case "$$tmp" in /*[!A-Za-z0-9._/-]*|"") echo "remote mktemp returned invalid path: $$tmp" >&2; exit 2 ;; /*) ;; *) echo "remote mktemp returned non-absolute path: $$tmp" >&2; exit 2 ;; esac; \
		cleanup() { $(LOCAL_FREEBSD_AMD64_SSH) rm -rf "$$tmp"; }; \
		trap cleanup EXIT; \
		$(LOCAL_FREEBSD_AMD64_SSH) "cat > $$tmp/facts" < "$(LOCAL_FREEBSD_AMD64_BINARY)"; \
		$(LOCAL_FREEBSD_AMD64_SSH) "cat > $$tmp/freebsd-release-gate.sh" < tools/freebsd-release-gate.sh; \
		$(LOCAL_FREEBSD_AMD64_SSH) chmod +x "$$tmp/facts" "$$tmp/freebsd-release-gate.sh"; \
		$(LOCAL_FREEBSD_AMD64_SSH) sh "$$tmp/freebsd-release-gate.sh" "$$tmp/facts"

local-openbsd-amd64-smoke: local-build-openbsd-amd64-binary
	@test -x "$(LOCAL_OPENBSD_AMD64_SSH)" || (echo "missing executable $(LOCAL_OPENBSD_AMD64_SSH); set LOCAL_OPENBSD_AMD64_SSH to an untracked SSH wrapper" >&2; exit 2)
	@set -e; \
		tmp="$$( $(LOCAL_OPENBSD_AMD64_SSH) mktemp -d )"; \
		case "$$tmp" in /*[!A-Za-z0-9._/-]*|"") echo "remote mktemp returned invalid path: $$tmp" >&2; exit 2 ;; /*) ;; *) echo "remote mktemp returned non-absolute path: $$tmp" >&2; exit 2 ;; esac; \
		cleanup() { $(LOCAL_OPENBSD_AMD64_SSH) rm -rf "$$tmp"; }; \
		trap cleanup EXIT; \
		$(LOCAL_OPENBSD_AMD64_SSH) "cat > $$tmp/facts" < "$(LOCAL_OPENBSD_AMD64_BINARY)"; \
		$(LOCAL_OPENBSD_AMD64_SSH) "cat > $$tmp/openbsd-release-gate.sh" < tools/openbsd-release-gate.sh; \
		$(LOCAL_OPENBSD_AMD64_SSH) chmod +x "$$tmp/facts" "$$tmp/openbsd-release-gate.sh"; \
		$(LOCAL_OPENBSD_AMD64_SSH) sudo -n sh "$$tmp/openbsd-release-gate.sh" "$$tmp/facts"

local-netbsd-amd64-smoke: local-build-netbsd-amd64-binary
	@test -x "$(LOCAL_NETBSD_AMD64_SSH)" || (echo "missing executable $(LOCAL_NETBSD_AMD64_SSH); set LOCAL_NETBSD_AMD64_SSH to an untracked SSH wrapper" >&2; exit 2)
	@set -e; \
		tmp="$$( $(LOCAL_NETBSD_AMD64_SSH) mktemp -d )"; \
		case "$$tmp" in /*[!A-Za-z0-9._/-]*|"") echo "remote mktemp returned invalid path: $$tmp" >&2; exit 2 ;; /*) ;; *) echo "remote mktemp returned non-absolute path: $$tmp" >&2; exit 2 ;; esac; \
		cleanup() { $(LOCAL_NETBSD_AMD64_SSH) rm -rf "$$tmp"; }; \
		trap cleanup EXIT; \
		$(LOCAL_NETBSD_AMD64_SSH) "cat > $$tmp/facts" < "$(LOCAL_NETBSD_AMD64_BINARY)"; \
		$(LOCAL_NETBSD_AMD64_SSH) "cat > $$tmp/netbsd-release-gate.sh" < tools/netbsd-release-gate.sh; \
		$(LOCAL_NETBSD_AMD64_SSH) chmod +x "$$tmp/facts" "$$tmp/netbsd-release-gate.sh"; \
		$(LOCAL_NETBSD_AMD64_SSH) sudo -n sh "$$tmp/netbsd-release-gate.sh" "$$tmp/facts"

local-dragonfly-amd64-smoke: local-build-dragonfly-amd64-binary
	@test -x "$(LOCAL_DRAGONFLY_AMD64_SSH)" || (echo "missing executable $(LOCAL_DRAGONFLY_AMD64_SSH); set LOCAL_DRAGONFLY_AMD64_SSH to an untracked SSH wrapper" >&2; exit 2)
	@set -e; \
		tmp="$$( $(LOCAL_DRAGONFLY_AMD64_SSH) mktemp -d )"; \
		case "$$tmp" in /*[!A-Za-z0-9._/-]*|"") echo "remote mktemp returned invalid path: $$tmp" >&2; exit 2 ;; /*) ;; *) echo "remote mktemp returned non-absolute path: $$tmp" >&2; exit 2 ;; esac; \
		cleanup() { $(LOCAL_DRAGONFLY_AMD64_SSH) rm -rf "$$tmp"; }; \
		trap cleanup EXIT; \
		$(LOCAL_DRAGONFLY_AMD64_SSH) "cat > $$tmp/facts" < "$(LOCAL_DRAGONFLY_AMD64_BINARY)"; \
		$(LOCAL_DRAGONFLY_AMD64_SSH) "cat > $$tmp/dragonfly-release-gate.sh" < tools/dragonfly-release-gate.sh; \
		$(LOCAL_DRAGONFLY_AMD64_SSH) chmod +x "$$tmp/facts" "$$tmp/dragonfly-release-gate.sh"; \
		$(LOCAL_DRAGONFLY_AMD64_SSH) sudo -n sh "$$tmp/dragonfly-release-gate.sh" "$$tmp/facts"

local-illumos-amd64-smoke: local-build-illumos-amd64-binary
	@test -x "$(LOCAL_ILLUMOS_AMD64_SSH)" || (echo "missing executable $(LOCAL_ILLUMOS_AMD64_SSH); set LOCAL_ILLUMOS_AMD64_SSH to an untracked SSH wrapper" >&2; exit 2)
	@set -e; \
		tmp="$$( $(LOCAL_ILLUMOS_AMD64_SSH) mktemp -d )"; \
		case "$$tmp" in /*[!A-Za-z0-9._/-]*|"") echo "remote mktemp returned invalid path: $$tmp" >&2; exit 2 ;; /*) ;; *) echo "remote mktemp returned non-absolute path: $$tmp" >&2; exit 2 ;; esac; \
		cleanup() { $(LOCAL_ILLUMOS_AMD64_SSH) rm -rf "$$tmp"; }; \
		trap cleanup EXIT; \
		$(LOCAL_ILLUMOS_AMD64_SSH) "cat > $$tmp/facts" < "$(LOCAL_ILLUMOS_AMD64_BINARY)"; \
		$(LOCAL_ILLUMOS_AMD64_SSH) "cat > $$tmp/illumos-release-gate.sh" < tools/illumos-release-gate.sh; \
		$(LOCAL_ILLUMOS_AMD64_SSH) chmod +x "$$tmp/facts" "$$tmp/illumos-release-gate.sh"; \
		$(LOCAL_ILLUMOS_AMD64_SSH) sh "$$tmp/illumos-release-gate.sh" "$$tmp/facts"

local-amd64-bsd-smoke: local-freebsd-amd64-smoke local-openbsd-amd64-smoke local-netbsd-amd64-smoke

local-candidate-smoke: local-dragonfly-amd64-smoke local-illumos-amd64-smoke

lima-stop:
	@for instance in '$(LIMA_DEV_INSTANCE)' '$(LIMA_DOCKER_INSTANCE)' '$(LIMA_FREEBSD_INSTANCE)'; do \
		$(LIMACTL) stop "$$instance" >/dev/null 2>&1 || true; \
	done
	@for flavor in $(LIMA_LINUX_FLAVORS); do \
		instance="$(LIMA_INSTANCE_PREFIX)-linux-$$(printf '%s' "$$flavor" | tr '/:' '--')"; \
		$(LIMACTL) stop "$$instance" >/dev/null 2>&1 || true; \
	done
