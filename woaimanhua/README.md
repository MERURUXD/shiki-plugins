# 我爱漫画 · Woaimanhua

Port of the anonymous public HTML path of
[Keiyoushi's Woaimanhua](https://github.com/keiyoushi/extensions-source/tree/c9a6cffc8f20150359f59372dc176afb83afe52d/src/zh/woaimanhua)
(Apache 2.0). Catalog, recent updates, keyword search, details and public
chapters use the upstream paths. Shiki does not request login, send
credentials, include locked chapters, or alter the site's VIP status.
Image bytes and logos are not bundled; tests use fictional fixtures.

Keiyoushi's index identifies 我爱漫画 as source `6607897191572493531`.
Listing and reading retain `/book/<id>` and `/chapter/<id>` paths,
but this Shiki port does not claim the old source ID until the backed-up
URL set and access semantics are validated against real migrations.
The pinned upstream supports extra browse filters not included here.

Initially checked the publisher's public ranking, detail page, and a
free browser chapter path. Not a claim of end-to-end live Shiki testing
or of permission to redistribute the site's content.
