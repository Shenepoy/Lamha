VERSION := $(shell cat VERSION)
GOLDFLAGS := -X github.com/lamha-app/lamha/internal/version.Version=$(VERSION)
# libspa's pkg-config metadata may include compiler flags rejected by cgo's
# default allow-list. Keep direct Makefile builds as portable as CI builds.
export CGO_CFLAGS_ALLOW ?= -fno-strict-overflow|-fno-strict-aliasing

.PHONY: run build test fmt appimage

run:
	go run -ldflags "$(GOLDFLAGS)" ./cmd/lamha

build:
	go build -ldflags "$(GOLDFLAGS)" -o bin/lamha ./cmd/lamha

test:
	go test ./...
	bash scripts/ci/test_appimage_gtk_runtime.sh
	bash scripts/ci/test_appimage_gdk_staging.sh

fmt:
	gofmt -w cmd internal

appimage:
	LAMHA_VERSION=$(VERSION) bash packaging/appimage/build.sh
