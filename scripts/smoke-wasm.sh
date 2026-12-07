#!/usr/bin/env bash
# Load staged WASM files in the selected Shiki runtime with local fictional fixtures.
# In the manifest, use "METHOD host/path?query" for exact HTTP assertions.
set -euo pipefail
if [[ $# -lt 2 || $# -gt 3 ]]; then
  printf 'Usage: %s SHIKI_CHECKOUT WASM_DIR [FIXTURE_MANIFEST]\n' "$0" >&2
  exit 2
fi
root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
shiki="$(cd -- "$1" && pwd -P)"
export SHIKI_SMOKE_WASM="$(cd -- "$2" && pwd -P)"
manifest="${3:-$root/migration/keiyoushi-zh-smoke.json}"
if [[ ! -f $manifest ]]; then
  printf 'Fixture manifest not found: %s (pass it as the third argument)\n' "$manifest" >&2
  exit 2
fi
export SHIKI_SMOKE_CASES="$(cd -- "$(dirname -- "$manifest")" && pwd -P)/$(basename -- "$manifest")"
export SHIKI_SMOKE_PLUGIN_ROOT="$root"
export GOWORK=off CGO_ENABLED=0
tmp="$(mktemp -d "${TMPDIR:-/tmp}/shiki-pilot-smoke.XXXXXXXX")"
trap 'rm -rf -- "$tmp"' EXIT
python3 - "$tmp/overlay.json" "$shiki/internal/plugin/zz_staged_plugin_smoke_test.go" "$root/scripts/testdata/wasm-smoke_test.go" <<'PY'
import json
import sys
from pathlib import Path
if Path(sys.argv[2]).exists():
    raise SystemExit("test overlay name already exists in the Shiki checkout")
Path(sys.argv[1]).write_text(json.dumps({"Replace": {sys.argv[2]: sys.argv[3]}}))
PY
go -C "$shiki" test -overlay "$tmp/overlay.json" -timeout 4m -v -count=1 -run '^TestStagedPluginFixture$' ./internal/plugin
