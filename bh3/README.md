# 《崩坏3》IP站

Go port of [Keiyoushi `src/zh/bh3`](https://github.com/keiyoushi/extensions-source/tree/c9a6cffc8f20150359f59372dc176afb83afe52d/src/zh/bh3), Apache-2.0. Rewritten for Shiki. The original comics belong to their rights holders; the plugin only resolves public pages of the [official site](https://comic.bh3.com/book) and bundles no pages, artwork, or logo.

Stable routes: `/book/{bookid}`, `/book/{bookid}/{chapterid}`. Search filters the small public catalogue locally and does not search chapter text. No latest ranking is offered. The plugin does not claim a Mihon source alias, execute the page's JavaScript, log in, go around access restrictions or accept arbitrary image hosts. HTML parsing is intentionally scoped to the publisher's known markup; unexpected formats are reported as errors. Fixtures are fictional.
