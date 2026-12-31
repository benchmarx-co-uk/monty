#!/usr/bin/env sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
mkdir -p "$ROOT/web/assets"

GOROOT=$(go env GOROOT)
if [ -f "$GOROOT/lib/wasm/wasm_exec.js" ]; then
  WASM_EXEC="$GOROOT/lib/wasm/wasm_exec.js"
elif [ -f "$GOROOT/misc/wasm/wasm_exec.js" ]; then
  WASM_EXEC="$GOROOT/misc/wasm/wasm_exec.js"
else
  echo "Go WASM runtime helper not found under $GOROOT" >&2
  exit 1
fi

cp "$WASM_EXEC" "$ROOT/web/assets/wasm_exec.js"
cd "$ROOT"
GOOS=js GOARCH=wasm go build -o web/assets/monty.wasm ./cmd/wasm
go run ./cmd/monty descriptors >"$ROOT/web/assets/component-descriptors.json"
python3 - "$ROOT/web/assets/component-descriptors.json" "$ROOT/web/assets/component-descriptors.mjs" <<'PY'
import json
import sys

with open(sys.argv[1], "r", encoding="utf-8") as source:
    payload = json.load(source)
with open(sys.argv[2], "w", encoding="utf-8") as target:
    target.write("export const descriptorPayload = ")
    json.dump(payload, target, ensure_ascii=False, separators=(",", ":"))
    target.write(";\n")
PY
