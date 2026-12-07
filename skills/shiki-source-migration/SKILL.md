---
name: shiki-source-migration
description: Port or batch-migrate comic source plugins to the Shiki Go/WASI SDK, with provenance, stable source and backup identities, offline contract fixtures, and a local runtime build gate. Use for new Shiki sources or upstream port updates, not for operating a published plugin index.
---

# Port Shiki sources

Work in an isolated checkout of `shiki-plugins` with a known revision of the sibling `shiki` SDK. Read the SDK's `Source`, `SourceInfo`, and `Env` contracts and one current plugin test before writing code. Record both checkout revisions; do not change the shared SDK, release configuration, remote branches, or signing keys as part of a trial.

## Qualify each candidate before porting

- Write down the original code URL, pinned tag/commit, path, license, and required notices. For a clean adapter to an official API, record the documentation URL and that no upstream code was copied. Check **content/API terms separately** from code permission; do not bundle upstream pages, artwork, or logos merely because the adapter code is open source.
- Record `ready` or `blocked`, with evidence. If the official or permitted path is unclear, requires unavailable authorization, or is blocked by a challenge, paywall, rate limit, or login requirement, stop that source and explain exactly what is missing. Do not circumvent the restriction or silently swap to a mirror.
- Give each module ID and source key a stable identity. For updates, preserve source key and manga/chapter URLs. Claim `MihonIDs` only if the exact original extension's ID **and** backed-up manga/chapter URL forms are demonstrated by an upstream reference and realistic fixtures: verify old backup identifiers resolve to the intended content. A similar name, domain, or fork is not proof. Leave an unverified alias unset and report it.

## Port and verify

1. Map listing/search, details, chapters, and pages. Use `sdk.Env` for HTTP; declare and constrain real hosts, honor rate limits, and implement only the source capabilities that are established. If there is no latest listing, set `HasLatest` false and return `sdk.ErrUnsupported`. Return stable IDs in listings and details, newest-first chapters, and pages in reading order. Include upstream attribution and intentional behavior omissions in the repository notes.
2. Exercise **listing → details → chapters → pages** through `sdktest`/local fictional fixtures. Check malformed or unknown IDs and the source's actual boundary cases (empty/final page, missing chapter metadata, unavailable images, or redirect/error). Confirm failures are distinguishable from genuinely empty listings. No live website traffic from test suites.
3. From the plugin checkout run `bash scripts/check-plugins.sh --shiki /path/to/shiki -- plugin-a plugin-b`. Then run again without the final names for existing sources as a regression check. The gate runs native fixtures, compiles `wasip1/wasm` reactors, loads their manifests with the real `shiki-repo` runtime, and verifies a temporary signed index and its referenced artifacts. This is not live browsing or proof that every API operation ran inside WASM. Use `--wasm-out /path/to/new-dir` only for a downstream local runtime check. Never deploy test artifacts or use a real signing key.
4. Report the per-source state (`blocked`, `ported`, or `verified`), identity/provenance, intentional incompatibilities, validated operations, no-live-coverage areas, and verification results. A failure stays a failure; do not promote a candidate merely because it compiles.

## Batch ownership

Use the established pstack workflow when available. Qualify candidates first, then give each porter exclusive ownership of one source directory and its fictional fixtures. A separate reviewer checks upstream provenance, identities, SDK mapping, and boundary behavior; the coordinator alone integrates shared files (README, NOTICE, build/distribution lists when authorized), runs the gate on the combined tree, and reports. One blocked source must not stop the rest of a batch, and only verified sources belong in its acceptance artifact.
