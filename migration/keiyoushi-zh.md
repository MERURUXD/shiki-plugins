# Keiyoushi Chinese-source trial

Inputs: [published repository v2 index](https://github.com/keiyoushi/extensions/blob/93f0e7273d73ca719b7796e53a47fa7b1900a047/index.pb),
[Keiyoushi source](https://github.com/keiyoushi/extensions-source/tree/c9a6cffc8f20150359f59372dc176afb83afe52d)
(Apache-2.0), and Shiki SDK/runtime `f1f264afa99224588496ae03943e40f47342cd3c`.
The old v1 JSON contains update placeholders and is not used to determine membership.
Provider URLs and upstream code licenses do not grant the right to redistribute any comic media.
This PR bundles no comic content, production key, release index, or compiled modules.

## Trial sources

Eight new modules passed; the target was ten, and two slots were left unfilled rather than including disqualified candidates.

| Source | Published Mihon ID | Alias in this PR | Guest contract and limits |
| --- | ---: | --- | --- |
| 崩坏3 IP站 | 5943234929466346733 | No | Publisher catalog, chapter JSON and image URLs spot-checked. |
| Digimon Web 中文 | 3133590428988410706 | Yes, path fixture | Publisher catalog and image markup spot-checked; reader only. |
| 咚漫 | 4222375517460530289 | No | Publisher catalog and a public reader checked; no paid/auth flows. |
| 漫画社 | 6230622879116184108 | Yes, path fixture | Public catalog, details and reader URL metadata spot-checked. |
| 泰拉记事社 | 4585134706567717130 | No | Publisher APIs and signed, expiring page URL metadata spot-checked; no token refresh extension. |
| 我爱漫画 | 6607897191572493531 | No | Public rank markup spot-checked; only unlocked entries, no actual downloaded pages. |
| xkcd 中文翻譯 | 8162821425156695837 | No | Public metadata checked; no grouped backup compatibility. The comic and translation are CC BY-NC 2.5. |
| 杂志迷 | 6466445276541048432 | Yes, path fixture | Public catalog checked; live issue lookup timed out, reader tested only against fictional fixtures. |

The aliases above are keyed by the released v2 IDs and original URL forms,
with fictional backup-shaped fixtures. No personal Mihon backup was opened or imported.
Unclaimed IDs are intentionally not added.

## Deliberate omissions

- MyComic, MangaBall, ACGN and Doge Manga: anonymous access check denied or challenged; no retry or workaround.
- SayManhwa Chinese variants: guest catalog was visible; terms and a public reader path could not be verified.
- MangaDex (both Chinese variants): its public service asks clients to report third-party MangaDex@Home image fetch results, which the current Shiki plugin SDK does not expose. Not included.
- 哔哩哔哩漫画、Manga Million、CCC、BookWalker Taiwan: the examined reader path depends on protected, encrypted, or entitlement flows; not included.
- NamiComi、WEBTOON: no compatible permission for the examined third-party integration was established.
- 漫本、漫画1234、CManhua：normal public reader or required catalog route could not be verified.
- Dragon Ball Multiverse 中文: dialogue uses browser overlays; returning the image alone would drop the translated text.

## Acceptance

The Instabox gate checks native fixture tests, WASI compilation, manifest loading,
and aggregate temporary index signature/artifact hashes. The separate Shiki runtime
test checks listing, search, details, chapters, declared aliases and page URL
resolution with fictional responses. The limited live observations above do not
constitute a complete smoke test against the providers or physical clients.
