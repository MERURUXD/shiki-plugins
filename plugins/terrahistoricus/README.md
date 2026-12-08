# 泰拉记事社

## Features

Browse two catalog topics and recent updates, search title names within each topic, and read chapters using the publisher's public JSON APIs. [Publisher catalog](https://comic.hypergryph.com/)

## Backup compatibility and limits

Manga and chapter URLs keep the `/api/comic/{id}` and `/api/comic/{id}/episode/{id}` forms. The plugin declares no Mihon backup alias. Signed image URLs can expire. The reader requests at most 120 pages and reports unexpected or unavailable page responses as errors. Account access and mirror fallback are outside the supported operations.

## Provenance

Go port of the Apache-2.0 Keiyoushi extension. Comic media remains with its rights holders. [Upstream source](https://github.com/keiyoushi/extensions-source/tree/c9a6cffc8f20150359f59372dc176afb83afe52d/src/zh/terrahistoricus)
