# 再漫画

## Features

Browse popular titles and updates, use the catalog filters, search by keyword, and read chapters. Browser links open the upstream mobile title page. The plugin can append a text page for reader comments. A Shiki administrator can exchange site credentials for a token or enter an existing token in source settings.

## Backup compatibility and limits

Mihon backups use source ID `524579092615598717`. Manga URLs store `<mangaId>` and chapter URLs store `<mangaId>/<chapterId>`.

The upstream account determines which chapters are available. The administrator must replace expired tokens or log in again. The login flow stores the token and discards the password after the exchange. When supported by the server, the Shiki host re-fetches an expired page list and retries the image once. [Reader and backup compatibility](../../docs/migration/copy-zai-parity.md)

## Provenance

Go port of `src/zh/zaimanhua` from Keiyoushi's extension source, licensed under Apache-2.0. The icon is an original geometric design. [Upstream repository](https://github.com/keiyoushi/extensions-source)
