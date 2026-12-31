.PHONY: help build build-native build-wasm build-desktop test test-go test-web serve run-example conformance

PORT ?= 8000

help:
	@printf '%s\n' \
		'Available targets:' \
		'  build         Build the native CLI and browser WASM' \
		'  build-native  Build the native CLI as ./monty' \
		'  build-wasm    Build the browser WASM assets' \
		'  build-desktop Build the Wails desktop application' \
		'  test          Run Go and frontend tests' \
		'  test-go       Run Go tests' \
		'  test-web      Run frontend tests' \
		'  serve         Build WASM and serve the browser app locally' \
		'  run-example   Run the shop revenue example' \
		'  conformance   Run native golden and WASM build checks (not cross-runtime)' \
		'  help          Show this help'

build: build-native build-wasm

build-native:
	go build -o monty ./cmd/monty

build-wasm:
	./scripts/build-wasm.sh

build-desktop:
	cd desktop && wails build -s -clean -nopackage

test: test-go test-web

test-go:
	go test ./...

test-web:
	node --test

serve: build-wasm
	python3 -m http.server $(PORT) --bind 127.0.0.1 --directory web

run-example:
	@go run ./cmd/monty run examples/shop-revenue.json

conformance:
	./scripts/test-conformance.sh
