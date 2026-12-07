# Shiki plugins

Source plugins for [Shiki](../shiki): 再漫画 (`zaimanhua`) and 拷贝漫画
(`copymanga`). Each is a Go `main` package built against the Shiki SDK into a
WebAssembly module.

- Test natively: `CGO_ENABLED=0 go test ./...` (fictional responses from
  `httptest`, no network).
- Build and sign a repository: `./build.ps1` writes the modules,
  `index.json` and `index.json.sig` to `dist/`. See the script for creating
  the signing key, which stays out of Git.

The SDK is taken from the sibling checkout (`replace` in `go.mod`).

Licensed under the Apache License 2.0; see `LICENSE` and `NOTICE` for where
each source was ported from.

## Keiyoushi Chinese source trial

The trial source directories and their [fixture manifest](migration/keiyoushi-zh-smoke.json)
are identified by their exact upstream paths and public-only limitations. See the
[trial report](migration/keiyoushi-zh.md) and the [migration skill](skills/shiki-source-migration/SKILL.md).
The production PowerShell list is unchanged. None of the trial commands publishes
a repository or uses a production signing key.

```bash
out="$(mktemp -d)"
trap 'rm -rf -- "$out"' EXIT
bash scripts/check-plugins.sh --shiki ../shiki --wasm-out "$out/wasm"
bash scripts/smoke-wasm.sh ../shiki "$out/wasm" migration/keiyoushi-zh-smoke.json
```
