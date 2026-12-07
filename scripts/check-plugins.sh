#!/usr/bin/env bash
# Local release gate: fixture tests, WASI reactor, Shiki runtime and signed index.
set -euo pipefail
umask 077

usage() {
  cat <<'USAGE'
Usage: scripts/check-plugins.sh [--shiki DIR] [--wasm-out NEW_DIR] [--] [PLUGIN ...]
Uses the sibling shiki checkout by default. With no plugin names, checks every
immediate directory containing main.go. Optionally exports only verified .wasm
files to a new directory. No release key, published index, or tracked files are
written; the temporary key and test index are discarded.
USAGE
}
die() { printf 'check-plugins: %s\n' "$*" >&2; exit 1; }

repo="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
shiki="$repo/../shiki"
wasm_out=""
while (( $# )); do
  case $1 in
    --shiki) (( $# >= 2 )) || die 'missing --shiki directory'; shiki=$2; shift 2 ;;
    --wasm-out) (( $# >= 2 )) || die 'missing --wasm-out directory'; wasm_out=$2; [[ -n $wasm_out ]] || die 'empty --wasm-out directory'; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    --) shift; break ;;
    -*) die "unknown option: $1" ;;
    *) break ;;
  esac
done
shiki="$(cd -- "$shiki" && pwd -P)" || die 'cannot open Shiki checkout (pass --shiki DIR)'
[[ -f $shiki/sdk/go.mod && -f $shiki/cmd/shiki-repo/main.go ]] || die 'Shiki SDK or shiki-repo is missing'
[[ -f $repo/go.mod ]] || die 'plugin repository go.mod is missing'
if [[ -n $wasm_out ]]; then
  [[ $wasm_out = /* ]] || wasm_out="$PWD/$wasm_out"
  [[ ! -e $wasm_out && ! -L $wasm_out && -d $(dirname -- "$wasm_out") ]] || die '--wasm-out must be new, with an existing parent'
fi
cd -- "$repo"

if (( $# == 0 )); then
  for candidate in */main.go; do
    [[ -f $candidate ]] || continue
    set -- "$@" "${candidate%/main.go}"
  done
fi
(( $# > 0 )) || die 'no plugins selected'
names=()
for p in "$@"; do
  [[ $p =~ ^[a-z0-9][a-z0-9_-]*$ ]] || die "invalid plugin directory name: $p"
  [[ -f $p/main.go && ! -L $p && ! -L $p/main.go ]] || die "missing or symlinked plugin: $p"
  for prior in "${names[@]:-}"; do [[ $prior != "$p" ]] || die "duplicate plugin: $p"; done
  names+=("$p")
done

work="$(mktemp -d "${TMPDIR:-/tmp}/shiki-plugin-check.XXXXXXXX")"
trap 'rm -rf -- "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Resolve the exact SDK selected by the caller without editing the repo's go.mod.
# The symlink also avoids version parsing if the checkout path contains an '@'.
ln -s "$shiki/sdk" "$work/sdk"
(
  export GOWORK=off
  cd -- "$work"
  go work init "$repo"
  GOWORK="$work/go.work" go work edit -replace "github.com/MERURUXD/shiki/sdk=$work/sdk"
)
hostos="$(GOWORK=off go env GOHOSTOS)"
hostarch="$(GOWORK=off go env GOHOSTARCH)"
host_go() { GOOS="$hostos" GOARCH="$hostarch" CGO_ENABLED=0 go "$@"; }

modules=()
failed=0
for p in "${names[@]}"; do
  printf '\n== %s: native fixtures ==\n' "$p"
  meta="$(GOWORK="$work/go.work" host_go list -f '{{.Name}} {{if or .TestGoFiles .XTestGoFiles}}tests{{end}}' "./$p")" || { failed=1; continue; }
  if [[ $meta != 'main tests' ]]; then
    printf 'Expected a main package with test files: %s\n' "$p" >&2
    failed=1
    continue
  fi
  if ! GOWORK="$work/go.work" host_go test -count=1 -v "./$p" | tee "$work/$p-fixtures.log"; then
    failed=1
    continue
  fi
  if ! grep -q '^--- PASS: Test' "$work/$p-fixtures.log"; then
    printf 'No native fixture test passed: %s\n' "$p" >&2
    failed=1
    continue
  fi

  printf '== %s: WASI reactor ==\n' "$p"
  module="$work/$p.wasm"
  if ! GOWORK="$work/go.work" GOOS=wasip1 GOARCH=wasm CGO_ENABLED=0 go build \
    -buildmode=c-shared -trimpath -ldflags=-s -o "$module" "./$p"; then
    failed=1
    continue
  fi
  modules+=("$module")
done
(( failed == 0 )) || die 'at least one plugin failed; no index was created'

printf '\n== Shiki runtime manifest gate ==\n'
GOWORK=off host_go -C "$shiki" build -o "$work/shiki-repo" ./cmd/shiki-repo
"$work/shiki-repo" keygen "$work/test.key" > "$work/test.pub"
"$work/shiki-repo" build -key "$work/test.key" -name 'Local acceptance only' -out "$work/index" "${modules[@]}"
rm -f -- "$work/test.key"
[[ -s $work/index/index.json && -s $work/index/index.json.sig ]] || die 'missing signed index output'

cat > "$work/verify.go" <<'GO'
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func must(ok bool, msg string) {
	if !ok {
		fmt.Fprintln(os.Stderr, "verify test index:", msg)
		os.Exit(1)
	}
}

func read(path string) []byte {
	b, err := os.ReadFile(path)
	must(err == nil, "cannot read "+path)
	return b
}

func main() {
	root := os.Args[1]
	pub, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(strings.TrimSpace(string(read(os.Args[2]))), "ed25519:"))
	must(err == nil && len(pub) == ed25519.PublicKeySize, "invalid test key")
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(read(filepath.Join(root, "index.json.sig")))))
	must(err == nil, "invalid signature encoding")
	data := read(filepath.Join(root, "index.json"))
	must(ed25519.Verify(pub, data, sig), "signature does not match")
	var ix struct {
		Format int
		Plugins []struct {
			ID, Version, URL, SHA256 string
			ABI int
			Size int64
			Sources []struct{ Key string }
			Icon *struct{ URL, SHA256 string }
		}
	}
	must(json.Unmarshal(data, &ix) == nil && ix.Format == 1, "unexpected index format")
	must(len(ix.Plugins) == len(os.Args[3:]), "unexpected plugin count")
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	remaining := map[string]int{}
	for _, path := range os.Args[3:] {
		remaining[hash(read(path))]++
	}
	asset := func(name string) []byte {
		must(name != "" && name != "." && name != ".." && filepath.Base(name) == name &&
			!strings.ContainsAny(name, "/\\:"), "unexpected asset path")
		return read(filepath.Join(root, name))
	}
	ids := map[string]bool{}
	for _, p := range ix.Plugins {
		must(p.ID != "" && !ids[p.ID] && p.Version != "" && p.ABI > 0 && len(p.Sources) > 0,
			"invalid or duplicate plugin manifest: "+p.ID)
		ids[p.ID] = true
		srcs := map[string]bool{}
		for _, s := range p.Sources {
			must(s.Key != "" && !srcs[s.Key], "invalid or duplicate source key: "+p.ID+"/"+s.Key)
			srcs[s.Key] = true
		}
		b := asset(p.URL)
		digest := hash(b)
		must(int64(len(b)) == p.Size && digest == p.SHA256 && remaining[digest] > 0,
			"module mismatch for "+p.ID)
		remaining[digest]--
		if p.Icon != nil {
			must(hash(asset(p.Icon.URL)) == p.Icon.SHA256, "icon mismatch for "+p.ID)
		}
	}
	fmt.Printf("Verified temporary index signature and %d module(s)\n", len(ix.Plugins))
}
GO
GOWORK=off host_go run "$work/verify.go" "$work/index" "$work/test.pub" "${modules[@]}"

if [[ -n $wasm_out ]]; then
  mkdir -- "$wasm_out"
  cp -- "${modules[@]}" "$wasm_out/"
  printf 'Verified modules copied to %s\n' "$wasm_out"
fi
