# SPDX-License-Identifier: GPL-2.0-only
SHELL := /bin/bash
OUT ?= out
GO ?= go
MANAGER ?= me.weishu.kernelsu
GOFLAGS := -trimpath -buildvcs=false -ldflags '-s -w -buildid= -R 65536 -X main.managerPackage=$(MANAGER)'
SOURCES := $(shell find cmd -type f ! -name '*_test.go') go.mod

.PHONY: all module release test test-ui preview clean binaries FORCE
all: module preview

$(OUT)/bgctl-%: $(SOURCES) FORCE
	@mkdir -p $(OUT)
	CGO_ENABLED=0 GOOS=linux GOARCH=$* $(GO) build $(GOFLAGS) -o $@ ./cmd/bgctl

binaries: $(OUT)/bgctl-arm64 $(OUT)/bgctl-amd64
module: binaries
	python3 scripts/package.py --out $(OUT) module

preview:
	python3 scripts/package.py --out $(OUT) preview

release: test all
	python3 scripts/package.py --out $(OUT) source

test:
	$(GO) vet ./...
	$(GO) test ./...
	python3 -m py_compile scripts/integrate.py scripts/package.py scripts/cloud-build-inputs.py scripts/package-anykernel.py scripts/anykernel-pin.py
	python3 -m unittest discover -s tests -p 'test_*.py'
	for script in packaging/*.sh.in module/*.sh; do sh -n "$$script" || exit 1; done
	for script in scripts/*.sh tests/qemu/run.sh; do bash -n "$$script" || exit 1; done
	node --check module/webroot/app.js

test-ui: preview
	node tests/ui.cjs

clean:
	rm -f -- "$(OUT)"/bgctl-arm64 "$(OUT)"/bgctl-amd64 "$(OUT)"/BlockGuard-*
