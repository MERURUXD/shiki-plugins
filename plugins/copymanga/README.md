# 拷贝漫画

## Features

Browse popular titles and updates, search by keyword, and read chapters in upstream page order. Choose an upstream mirror in the source settings. Browser links use the selected mirror. The optional end-of-chapter comment page supports reverse order and a Go/RE2 block pattern.

## Backup compatibility and limits

Mihon import and export use the Copy3000 source ID `7238667504044899585`. The stored manga form is `/comic/<pathWord>` and the chapter form is `<pathWord>/chapter/<uuid>`.

Copy20 ID `6696312508930833206` is import-only. Its chapter normalization requires a Shiki server that supports `MihonImportAliases`. Account data, remote bookshelves, and comment-only chapters are outside the import scope. Chapter hiding is outside the shared source catalog. [Copy20 compatibility and evidence](../../docs/migration/copy-zai-parity.md#copy20-备份)

## Provenance

Go port of `src/zh/copy3000` from aar0u/manga-extensions, an Apache-2.0 fork of Keiyoushi's extension source. The icon is an original geometric design. [Upstream repository](https://github.com/aar0u/manga-extensions)
