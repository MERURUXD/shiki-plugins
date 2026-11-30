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
