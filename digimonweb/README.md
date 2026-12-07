# Digimon Web (Chinese)

Apache-2.0 Go port of [Keiyoushi's DigimonWeb extension](https://github.com/keiyoushi/extensions-source/tree/c9a6cffc8f20150359f59372dc176afb83afe52d/src/all/digimonweb), pinned at `c9a6cffc8f20150359f59372dc176afb83afe52d`.

Uses the publisher's [public Chinese Digimon Dreamers catalog](https://digimon.net/digimondreamers/cn/). No scraping of account-only content, paywalls, or alternate hosts; no third-party artwork or pages are bundled. Images and trademarks remain their respective owners' property, and the source links readers back to the official catalog. The Japanese and English catalogs are deliberately not included in this migration.

The Keiyoushi repository v2 index record for `eu.kanade.tachiyomi.extension.all.digimonweb` v1.6.1 associates Chinese (`zh`) with `3133590428988410706`. The upstream stores `/digimondreamers/cn/` as the manga URL and domain-free episode paths such as `/digimondreamers/cn/ep_003/` as chapter URLs. The port preserves those stable IDs without fabricating upload times, and tests that saved chapter URLs resolve to corresponding ordered pages. The catalog lists one work and does not offer a latest listing. Tests use fictional HTML fixtures; no protected/live asset is included.
