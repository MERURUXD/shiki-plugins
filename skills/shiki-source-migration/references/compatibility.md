# Identity and offline fixtures

## Establish backup compatibility

Compare the exact edition in published release metadata with the extension code that writes manga and chapter URLs. For Keiyoushi, [the migration record](../../../docs/migration/keiyoushi-zh.md) links a pinned v2 index and explains why the legacy JSON can mislead. Check that the release covers your edition. Preserve 64-bit IDs exactly when decoding or editing JSON.

Use `SourceInfo.MihonIDs` only with evidence for the ID and both stored URL forms. Reopen fictional saved records through details, chapters and pages. Include alternate groupings and malformed IDs. A display title, chapter number or matching site name cannot establish identity. If a grouping, language or path is uncertain, document the gap and omit the new claim.

For a different import dialect, use `MihonImportAliases` only with a mapping the pinned host supports. Test the import mapping and keep the ordinary export identity. [Copy20](../../../docs/migration/copy-zai-parity.md) illustrates the comic UUID rule. That rule is specific to those URL forms.

## Exercise the host

- Use [bh3's native tests](../../../plugins/bh3/main_test.go) as an example of `httptest`, `sdktest.To` and `sdktest.Env`. Serve fictional responses and reject unexpected calls. Cover pagination, errors, unavailable chapters and any filters or preferences. Use no live requests, credentials or personal backups.
- Add an object to [smoke.json](../../../tests/fixtures/smoke.json) for each source key. Read [stageCase and the assertions](../../../tests/runtime/_wasm_smoke_test.go). Set `id`, `source`, `contentRating`, `query`, `mangaURL`, `chapterURL`, `firstPageURL` and `routes`. Assert `mihonIds` explicitly, including `[]` for none. Include import-only aliases when declared.
- Choose a work returned by both Popular and search. For a single-series extension without upstream search, a truthful local title match can work. Document the difference. Details must preserve the URL and include title and author unless the source lacks author data. Assert the first chapter and its first page URL.
- Map each request to a repository-relative file, e.g. `"GET example.org/books?page=1": "plugins/example/testdata/list.json"`. A trailing `?` requires no query. Omitting it ignores the query. Never mix exact and unchecked queries for the same method, host and path. Test additional calls and failures natively.
