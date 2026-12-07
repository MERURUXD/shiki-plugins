# 泰拉记事社

Go port of [Keiyoushi `src/zh/terrahistoricus`](https://github.com/keiyoushi/extensions-source/tree/c9a6cffc8f20150359f59372dc176afb83afe52d/src/zh/terrahistoricus), Apache-2.0. Rewritten for the Shiki SDK. Comics are hosted on the publisher's [official site](https://comic.hypergryph.com/) and are not redistributed with the plugin.

The two original listing topics are pages one and two. Search filters titles in each topic. Uses only the public JSON catalog, episode details, and page metadata. Manga and chapter keys preserve the `/api/comic/{id}` and `/api/comic/{id}/episode/{id}` shapes. The plugin claims no Mihon source alias. There is no image retry workaround, credentials, or mirror fallback. Chapter pages are resolved in order, with a conservative cap of 120 page requests; a timed-out, restricted or unexpected response fails rather than becoming a partial successful result. Native and runtime fixtures are made up; no comic media is included.
