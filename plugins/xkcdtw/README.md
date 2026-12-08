# xkcd 中文翻譯

## Features

Browse and search the Traditional Chinese series. Static strips have a text page with attribution and the translator's caption when available. Interactive strips remain available on the translator's site. [Translator's index](https://xkcd.tw/api/strips.json)

## Backup compatibility and limits

The catalog uses the single manga ID `SINGLE` and slash-prefixed strip numbers as chapter URLs. Keiyoushi lists Chinese Mihon source ID `8162821425156695837`. The adapter leaves the alias unset because upstream backups can group the comics by year or month. Latest and English-site fallback are outside the supported operations.

## Provenance

The Go adapter is an Apache-2.0 port of the Keiyoushi xkcd extension. Randall Munroe creates xkcd. CQD and contributors maintain the unofficial Traditional Chinese translation. Comic and translation material is licensed separately under CC BY-NC 2.5. Use the artwork noncommercially. [Upstream source](https://github.com/keiyoushi/extensions-source/tree/c9a6cffc8f20150359f59372dc176afb83afe52d/src/all/xkcd) · [Original comic](https://xkcd.com/) · [Translation](https://xkcd.tw/) · [Media license](https://creativecommons.org/licenses/by-nc/2.5/)
