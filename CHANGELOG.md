# Changelog

All notable changes to this project will be documented in this file.

This project follows [Semantic Versioning](https://semver.org/).

## Unreleased

### ⚠ BREAKING CHANGES

* `RefreshIdentitiesCache`, `PatchIdentitiesLDAPUser`, and `UpdateIdentitiesLDAPObjectFilter` no longer return a redundant boolean — they now return `error` directly. Callers that check the boolean should switch to checking `err` only.

### Features

* add Accept header constants to eliminate string duplication across endpoint helpers
* add concurrent-access test for token providers
* add test helpers for httptest server setup

### Bug Fixes

* add nil check for baseURL in NewClient to prevent panic
* add missing Accept header to CAS table state operations
* add missing Accept header to DeleteBatchJob
* remove redundant parameter validation in uploadBatchFileFromReader
* tighten golangci-lint exclusion rules

### Code Refactoring

* simplify identities API by removing redundant boolean return values
* unify parameter naming: jobId→jobID, serverId→serverID, contextId→contextID
* remove otelhttp transport wrapper from token HTTP client (rely on application-level spans)
* remove unnecessary ErrInvalidParameter.Unwrap method

### Documentation

* add polling interval guidance to WaitBatchJobCompleted godoc
* translate Chinese comments to English in identities.go

### Dependencies

* update golang.org/x/net from v0.43.0 to v0.50.0
* add github.com/stretchr/testify for test assertions

### Test Improvements

* add table-driven tests for ParseURL, TokenURL, ErrorResponse
* add testify assertions across new test files
* add parallel test execution to most httptest-based tests
* add tests for UploadFile, GetComputeJobsList, GetIdentitiesUsers, GetConfiguration
* add t.Helper() to test helpers

## [1.2.0](https://github.com/dingdayu/go-viya/compare/v1.1.0...v1.2.0) (2026-12-16)


### Features

* add versioned REST contracts and bounded content reads ([a4a64bb](https://github.com/dingdayu/go-viya/commit/a4a64bb4db091656e74698d0116fba3f13ab1266))


### Bug Fixes

* harden batch submission, receipts, pagination, and bounded reads ([905da42](https://github.com/dingdayu/go-viya/commit/905da420b2b8c24c9fa90d3ab0b4e28e83264d55))


### Miscellaneous Chores

* resolve golangci-lint findings ([2cae291](https://github.com/dingdayu/go-viya/commit/2cae291fb28d8901421004773ad4c31658245f6e))

## [1.1.0](https://github.com/dingdayu/go-viya/compare/v1.0.0...v1.1.0) (2026-12-15)


### Features

* add Batch service facade pilot ([#74](https://github.com/dingdayu/go-viya/issues/74)) ([469344b](https://github.com/dingdayu/go-viya/commit/469344b8ae26e53c30d60c5d2a705e8eb556083a))
* add CAS, Reports, and Models facades ([#77](https://github.com/dingdayu/go-viya/issues/77)) ([822f135](https://github.com/dingdayu/go-viya/commit/822f1357a56ab4fc84d6258fe7a6c8d4cb682b10))
* add Compute service facade ([#75](https://github.com/dingdayu/go-viya/issues/75)) ([eec501d](https://github.com/dingdayu/go-viya/commit/eec501db6306ab6500bfcdf7e305e753f51205d3))
* add debug logger option ([#70](https://github.com/dingdayu/go-viya/issues/70)) ([73cb3ea](https://github.com/dingdayu/go-viya/commit/73cb3ea76f14320f292ec71963585cad27d0ec1e))
* add file, caslib, group, and project lookups ([#73](https://github.com/dingdayu/go-viya/issues/73)) ([41baa84](https://github.com/dingdayu/go-viya/commit/41baa84eca2aefd2adfa1a8286385dc1bf116253))
* add identity group listing ([#72](https://github.com/dingdayu/go-viya/issues/72)) ([71a03b9](https://github.com/dingdayu/go-viya/commit/71a03b9a90d4f5667958effceef1782cee0a3f5d))
* add Identity, Files, and JobExecution facades ([#76](https://github.com/dingdayu/go-viya/issues/76)) ([c427de9](https://github.com/dingdayu/go-viya/commit/c427de94f4bee159cfbcaccfacdf88f60e84b2c0))
* allow a custom HTTP client ([#67](https://github.com/dingdayu/go-viya/issues/67)) ([13cc040](https://github.com/dingdayu/go-viya/commit/13cc0409a37be0de75cf60345d47f015eef73a49))
* allow a token provider tracer ([#69](https://github.com/dingdayu/go-viya/issues/69)) ([dcbdfd4](https://github.com/dingdayu/go-viya/commit/dcbdfd4d0a7cd5564119360abcb34708ae2b4afc))
* **compute:** expose count presence in output pages ([926f9aa](https://github.com/dingdayu/go-viya/commit/926f9aa628d566ecac79ebaa4d175e3b60df67bc))
* add Compute output paging, Job Execution helpers, Studio code export, and Visual Analytics report operations ([#83](https://github.com/dingdayu/go-viya/issues/83)) ([22c3fad](https://github.com/dingdayu/go-viya/commit/22c3fad16ee0128b9d5c4dabd76a07bbe2968970))
* **viya:** add current identity and folder lookups ([241ab75](https://github.com/dingdayu/go-viya/commit/241ab75e0433bde3eac9a6a9000e9fd2be3ca0f8))
* **viya:** stream bounded batch file downloads ([354b12a](https://github.com/dingdayu/go-viya/commit/354b12a7f0a460366697341270c27a4c214cde49))
* **viya:** support custom HTTP client for token requests ([fab5ac6](https://github.com/dingdayu/go-viya/commit/fab5ac639ca496ebb6465e1428c349d593f352c2))


### Bug Fixes

* **batch:** reject partial full-file downloads ([2ab0303](https://github.com/dingdayu/go-viya/commit/2ab03038c1c0d0e1fc82948df16f8da57c5ad47c))
* **viya:** align Visual Analytics report contracts ([a995e03](https://github.com/dingdayu/go-viya/commit/a995e0360577b9593f087e5c439cd915184ef889))
* **viya:** preserve compute and batch status presence ([bcd669a](https://github.com/dingdayu/go-viya/commit/bcd669aa16f3b4dbca348800124efbe6545afbc2))
* **viya:** reject incomplete PNG exports ([7a06584](https://github.com/dingdayu/go-viya/commit/7a06584051c01f00fe2343d341fd7bb23f0d5603))


### Code Refactoring

* isolate resty behind internal/rest ([#71](https://github.com/dingdayu/go-viya/issues/71)) ([6fb6ca1](https://github.com/dingdayu/go-viya/commit/6fb6ca1fb85f4d5cd8f2b897bd6b3ceb2a98e45f))


### Miscellaneous Chores

* **deps:** bump the go-dependencies group with 2 updates ([#82](https://github.com/dingdayu/go-viya/issues/82)) ([d4666e8](https://github.com/dingdayu/go-viya/commit/d4666e8cb3721c63115bde278d94fd612b927927))

### CLI migration

* Viya CLI moved to [dingdayu/viya-cli](https://github.com/dingdayu/viya-cli). Its commands, examples, embedded Skill, and binary releases are maintained there. This SDK release provides the Go module required by the standalone CLI.

## [1.0.0](https://github.com/dingdayu/go-viya/compare/v0.10.0...v1.0.0) (2026-12-11)


### Stability

This release freezes the exported API, error sentinels, and JSON field
semantics. The compatibility and deprecation policy is documented in
[`docs/compatibility.md`](docs/compatibility.md).

There are no breaking changes from v0.10.0. `NewClient`,
`ErrInvalidParameter`, and the default-client helpers remain available but
deprecated; they will be removed no earlier than v2.0.0.

### Quality

* Root-package coverage is 81.4%.
* CI runs `gorelease`, `apidiff -incompatible`, `govulncheck`, race tests, and
  Go 1.26/1.27 compatibility jobs.
* Added black-box tests, runnable examples, and fuzz targets for error decoding
  and hyperlink resolution.

### Miscellaneous Chores

* prepare v1.0.0 ([#65](https://github.com/dingdayu/go-viya/issues/65)) ([e134efe](https://github.com/dingdayu/go-viya/commit/e134efee156fe9c338ff8fab946b4855900c5318))

## [0.10.0](https://github.com/dingdayu/go-viya/compare/v0.9.0...v0.10.0) (2026-12-03)


### ⚠ BREAKING CHANGES

* add If-Match options, ETags, and streaming downloads ([#58](https://github.com/dingdayu/go-viya/issues/58))
* return typed configuration and report responses ([#57](https://github.com/dingdayu/go-viya/issues/57))
* clean up public type names ([#56](https://github.com/dingdayu/go-viya/issues/56))
* add error-returning constructor and transport options ([#54](https://github.com/dingdayu/go-viya/issues/54))

### Features

* add error-returning constructor and transport options ([#54](https://github.com/dingdayu/go-viya/issues/54)) ([5d52d0d](https://github.com/dingdayu/go-viya/commit/5d52d0df3da996a3f31004b9a719ddf6e86f6786))
* add If-Match options, ETags, and streaming downloads ([#58](https://github.com/dingdayu/go-viya/issues/58)) ([4370ded](https://github.com/dingdayu/go-viya/commit/4370dedf14fcd4b9f722b6e4bb4802bf7989d2e0))
* allow a custom tracer provider ([#61](https://github.com/dingdayu/go-viya/issues/61)) ([c59da70](https://github.com/dingdayu/go-viya/commit/c59da7049efa2383ee741895c69ac515f0a7452e))
* clean up public type names ([#56](https://github.com/dingdayu/go-viya/issues/56)) ([1064a32](https://github.com/dingdayu/go-viya/commit/1064a325fd406e6bf25efc79b1eaeb92036d98cd))
* return typed configuration and report responses ([#57](https://github.com/dingdayu/go-viya/issues/57)) ([7eb0d27](https://github.com/dingdayu/go-viya/commit/7eb0d2785cb20eb37e7dd43a740ac4dab9433ca1))


### Miscellaneous Chores

* document package and test Go 1.26/1.27 ([#59](https://github.com/dingdayu/go-viya/issues/59)) ([d8227e0](https://github.com/dingdayu/go-viya/commit/d8227e06f900769a8183786d2c52f497f4e82797))

## [0.9.0](https://github.com/dingdayu/go-viya/compare/v0.8.1...v0.9.0) (2026-12-02)


### Features

* add default timeout, retries, and client close ([#47](https://github.com/dingdayu/go-viya/issues/47)) ([dbd0371](https://github.com/dingdayu/go-viya/commit/dbd0371c11f733401f6d050ee23f8b4603730da5))
* add pagination iterator and wait helpers ([#52](https://github.com/dingdayu/go-viya/issues/52)) ([7c18313](https://github.com/dingdayu/go-viya/commit/7c183134164849b59ebb2a4ccb6d5ae677df2058))
* add typed API errors and shared request executor ([#45](https://github.com/dingdayu/go-viya/issues/45)) ([fc9902f](https://github.com/dingdayu/go-viya/commit/fc9902fad7091fd9398728625bc61e683ad2103b))


### Bug Fixes

* preserve OAuth error causes and share token refreshes ([#48](https://github.com/dingdayu/go-viya/issues/48)) ([2be6863](https://github.com/dingdayu/go-viya/commit/2be68639f827cab4b6d10cb37b9ab2aa27319dfe))
* reject unsafe hypermedia links ([#51](https://github.com/dingdayu/go-viya/issues/51)) ([b2945f2](https://github.com/dingdayu/go-viya/commit/b2945f2e3decc1c60ab71efc78e17dc65ebc5369))


### Code Refactoring

* route compute helpers through the shared executor ([#49](https://github.com/dingdayu/go-viya/issues/49)) ([2c32fdd](https://github.com/dingdayu/go-viya/commit/2c32fdd02b4df5a9c80b279cf6ebbd2946b6ef64))
* route remaining service helpers through the shared executor ([#50](https://github.com/dingdayu/go-viya/issues/50)) ([dce457d](https://github.com/dingdayu/go-viya/commit/dce457d711afc06e0456ea2ee97813b0eeb6dd0c))


### Miscellaneous Chores

* add coverage gate, govulncheck, and sync v0.9 docs ([#53](https://github.com/dingdayu/go-viya/issues/53)) ([e98c354](https://github.com/dingdayu/go-viya/commit/e98c3542b40175f583381f328899510b2e7543f0))

## [0.8.1](https://github.com/dingdayu/go-viya/compare/v0.8.0...v0.8.1) (2026-12-01)


### Miscellaneous Chores

* **deps:** bump the go-dependencies group with 4 updates ([#39](https://github.com/dingdayu/go-viya/issues/39)) ([184d2f2](https://github.com/dingdayu/go-viya/commit/184d2f2077c92f10f8804c4fd1ff0b117325865e))
* **release:** group dependabot updates and retire goreleaser ([#32](https://github.com/dingdayu/go-viya/issues/32)) ([d0f205e](https://github.com/dingdayu/go-viya/commit/d0f205e0dff910c33b6f2c2e6645e20b532d2aac))

## [0.8.0](https://github.com/dingdayu/go-viya/compare/v0.7.0...v0.8.0) (2026-10-28)


### Features

* add reports and model management helpers ([#22](https://github.com/dingdayu/go-viya/issues/22)) ([df5010c](https://github.com/dingdayu/go-viya/commit/df5010c58aa699dc98943e528e3aeed928dcfb00))


### Code Refactoring

* remove unused testhelpers_test.go ([6a07158](https://github.com/dingdayu/go-viya/commit/6a071587f32d223f65cf979ac49a6f913d88b1dd))


### Miscellaneous Chores

* **ci:** add changelog sections to release-please config ([085aa2a](https://github.com/dingdayu/go-viya/commit/085aa2a235cdb29f13f6762efb99e76bb2d9cd1e))
* **deps:** bump actions/checkout from 6 to 7 ([#25](https://github.com/dingdayu/go-viya/issues/25)) ([42eacd8](https://github.com/dingdayu/go-viya/commit/42eacd8724aab5ff57f24b5bf18d2655115ceec4))
* **deps:** bump go.opentelemetry.io/otel from 1.44.0 to 1.45.0 ([#33](https://github.com/dingdayu/go-viya/issues/33)) ([e549aac](https://github.com/dingdayu/go-viya/commit/e549aac6c3c9fce5c0f34fe44a3d667676376783))
* **deps:** clean up stale go.sum entries after dependency updates ([9279ef3](https://github.com/dingdayu/go-viya/commit/9279ef35e8bbc9d6ec023026ad5a7f2d5b3eea2a))
* **deps:** update GitHub Actions bot bumps ([#31](https://github.com/dingdayu/go-viya/issues/31)) ([3ac8898](https://github.com/dingdayu/go-viya/commit/3ac8898d471a717a893e70cf7d67ebad35bc3f21))
* **deps:** update Go dependencies ([#30](https://github.com/dingdayu/go-viya/issues/30)) ([1543a47](https://github.com/dingdayu/go-viya/commit/1543a47c90c4db273a171e4b1b4aa728892e7d90))
* **deps:** update Go version to 1.26.0 and bump golang.org/x/oauth2 to v0.37.0 ([bedb18c](https://github.com/dingdayu/go-viya/commit/bedb18caabc92a773c0592fd85fa3b6686257133))
* **deps:** update resty.dev/v3 to v3.0.0-rc.4 and golang.org/x/net to v0.62.0 ([6a1d35e](https://github.com/dingdayu/go-viya/commit/6a1d35e689385191125df2e3bf3ce406403e9086))
* fix golangci-lint quote style, add package comment, and cleanup tests ([1dd7963](https://github.com/dingdayu/go-viya/commit/1dd7963a71111fa89ca499595697e3f88332ffb1))

## [0.7.0](https://github.com/dingdayu/go-viya/compare/v0.6.0...v0.7.0) (2026-05-14)


### ⚠ BREAKING CHANGES

* method parameters renamed for consistency
* RefreshIdentitiesCache, PatchIdentitiesLDAPUser, and UpdateIdentitiesLDAPObjectFilter now return error instead of (bool, error)

### Features

* add Accept header constants for SAS Viya REST APIs ([2975076](https://github.com/dingdayu/go-viya/commit/2975076e1bc5d6dfc17b77a168a8c6d15e6ff059))


### Bug Fixes

* add nil check for baseURL and Accept header ([53c3a92](https://github.com/dingdayu/go-viya/commit/53c3a92a66eb10906054e76c2c3f62a4729ff49b))
* remove omitempty from JobConditionCode fields ([613c2ed](https://github.com/dingdayu/go-viya/commit/613c2ed449595c63ef832414b285da3ed6d8b8d2))
* remove redundant parameter validation in uploadBatchFileFromReader ([23d0ad4](https://github.com/dingdayu/go-viya/commit/23d0ad4a9c740267814cb06e30f7c94c0bf02763))


### Code Refactoring

* rename jobId to jobID in batch jobs ([50d329e](https://github.com/dingdayu/go-viya/commit/50d329e79cb75c30ca7d23ea740fa3b5fda2ff86))
* simplify identities API to return error only ([2dc9dee](https://github.com/dingdayu/go-viya/commit/2dc9deee39aa98581b766e5a27d1a16354465473))

## [0.6.0](https://github.com/dingdayu/go-viya/compare/v0.5.0...v0.6.0) (2026-05-11)(https://github.com/dingdayu/go-viya/compare/v0.5.0...v0.6.0) (2026-05-11)


### Features

* add workflow orchestration ([#13](https://github.com/dingdayu/go-viya/issues/13)) ([f9c9233](https://github.com/dingdayu/go-viya/commit/f9c923370ae80313996582367c65d2b9393b6cd1))

## [0.5.0](https://github.com/dingdayu/go-viya/compare/v0.4.0...v0.5.0) (2026-05-09)


### ⚠ BREAKING CHANGES

* NewClientCredentialsTokenProvider, NewPasswordTokenProvider, NewAuthCodeTokenProvider now accept *url.URL instead of string baseURL.

### Features

* use *url.URL for baseURL in token providers ([d30aa69](https://github.com/dingdayu/go-viya/commit/d30aa69546f26920aea2402ad0e513ad11a6dca2))

## [0.4.0](https://github.com/dingdayu/go-viya/compare/v0.3.0...v0.4.0) (2026-05-07)


### ⚠ BREAKING CHANGES

* The auth middleware is now injected via Option. Direct modifications to NewClient's internal middleware logic should be replaced with WithAuthMiddleware.
* Rename PatchIdentitiesLDAPGroup to PatchIdentitiesLDAPUser to match its actual functionality (updating LDAP user provider configuration).

### Features

* rename PatchIdentitiesLDAPGroup to PatchIdentitiesLDAPUser ([7a13e53](https://github.com/dingdayu/go-viya/commit/7a13e5349dc94db04c896de6a7d671ce0e9931c7))


### Bug Fixes

* add input validation ([b9424f6](https://github.com/dingdayu/go-viya/commit/b9424f6aa7232d1ba021240915df149c5c2ae51a))
* improve error handling ([db7b75f](https://github.com/dingdayu/go-viya/commit/db7b75fa01cfcf8b4592b15ac5ab3bc196db074a))
* make defaultClient thread-safe ([65b8c8d](https://github.com/dingdayu/go-viya/commit/65b8c8d3e2a866aa5ad156dad0599ed70e739185))
* migrate golangci-lint config from v1 to v2 ([10420a4](https://github.com/dingdayu/go-viya/commit/10420a4a5262531678a52fb5f615489b169f2e3d))
* remove initial release version from release-please config ([07f15ea](https://github.com/dingdayu/go-viya/commit/07f15ea9f7fe407c7e9756156d786886af846dd6))
* revert release version to 0.3.0 in release-please manifest ([b82935c](https://github.com/dingdayu/go-viya/commit/b82935cd385bb03307930f5958eefea93a4e90bf))
* wrap token fetch errors with ErrViyaAuthFailed for errors.Is ([f079568](https://github.com/dingdayu/go-viya/commit/f079568eebbab8bd937e665c4078fda2910cc868))


### Code Refactoring

* decouple auth middleware from NewClient ([2192f48](https://github.com/dingdayu/go-viya/commit/2192f48f6ca5a09a7d29d8dfab8674874fe0ab67))

## [0.4.0](https://github.com/dingdayu/go-viya/compare/github.com/dingdayu/go-viya-v0.3.0...github.com/dingdayu/go-viya-v0.4.0) (2026-05-07)


### ⚠ BREAKING CHANGES

* The auth middleware is now injected via Option. Direct modifications to NewClient's internal middleware logic should be replaced with WithAuthMiddleware.
* Rename PatchIdentitiesLDAPGroup to PatchIdentitiesLDAPUser to match its actual functionality (updating LDAP user provider configuration).
* GetDefaultClient now returns (*Client, error) and reports ErrDefaultClientNotSet when no default client is configured.

### Features

* add batch file reader upload ([b426a0a](https://github.com/dingdayu/go-viya/commit/b426a0acd8ff8aec1cf7638168587ebe30d6bdec))
* add compute api client ([1c1d2fc](https://github.com/dingdayu/go-viya/commit/1c1d2fccc527d301434743b16b87aa05fef012af))
* add data files and job execution APIs ([23f338d](https://github.com/dingdayu/go-viya/commit/23f338dfa4954c89b5bd18e5d2188bfeea02ad43))
* add viya CLI CAS discovery ([30156f6](https://github.com/dingdayu/go-viya/commit/30156f633fdceecbbf93d4a7a289b62dcd31cc30))
* expand batch api coverage ([a1ef1c4](https://github.com/dingdayu/go-viya/commit/a1ef1c4092808119ad406a0b481d2b0838c0d60a))
* rename PatchIdentitiesLDAPGroup to PatchIdentitiesLDAPUser ([7a13e53](https://github.com/dingdayu/go-viya/commit/7a13e5349dc94db04c896de6a7d671ce0e9931c7))
* report missing default client ([b37bd39](https://github.com/dingdayu/go-viya/commit/b37bd39db88091c3a81806fa5c857ba428b93d4c))
* return batch job from wait helper ([629f8c5](https://github.com/dingdayu/go-viya/commit/629f8c5b79adb0afc0def533a1b4f6e82053c46b))


### Bug Fixes

* add input validation ([b9424f6](https://github.com/dingdayu/go-viya/commit/b9424f6aa7232d1ba021240915df149c5c2ae51a))
* change fatal errors to non-fatal in token provider tests ([6efed61](https://github.com/dingdayu/go-viya/commit/6efed61a2558caaf1423ee2059d5cbf7d142b1c7))
* improve error handling ([db7b75f](https://github.com/dingdayu/go-viya/commit/db7b75fa01cfcf8b4592b15ac5ab3bc196db074a))
* make defaultClient thread-safe ([65b8c8d](https://github.com/dingdayu/go-viya/commit/65b8c8d3e2a866aa5ad156dad0599ed70e739185))
* migrate golangci-lint config from v1 to v2 ([10420a4](https://github.com/dingdayu/go-viya/commit/10420a4a5262531678a52fb5f615489b169f2e3d))
* refresh viya tokens with current context ([6e831d0](https://github.com/dingdayu/go-viya/commit/6e831d0fc15c2492ba3cb41c3035850c0ac426f3))
* refresh viya tokens with current context ([96d1999](https://github.com/dingdayu/go-viya/commit/96d1999c385fd3225cbf1f0cac21ef7e7ddd5274))
* remove initial release version from release-please config ([07f15ea](https://github.com/dingdayu/go-viya/commit/07f15ea9f7fe407c7e9756156d786886af846dd6))
* wrap token fetch errors with ErrViyaAuthFailed for errors.Is ([f079568](https://github.com/dingdayu/go-viya/commit/f079568eebbab8bd937e665c4078fda2910cc868))


### Code Refactoring

* decouple auth middleware from NewClient ([2192f48](https://github.com/dingdayu/go-viya/commit/2192f48f6ca5a09a7d29d8dfab8674874fe0ab67))

## v0.3.0 - 2026-04-30

### Added

- Added Compute API helpers for contexts, sessions, jobs, job state, logs, and listings.
- Added broader Batch API coverage for servers, contexts, jobs, file sets, file upload, input, output, and state management.
- Added CAS discovery helpers for servers, caslibs, tables, columns, and sample rows.
- Added CAS data operations for CSV upload, table promotion, and explicit server-aware table load and unload workflows.
- Added Files Service helpers for listing, uploading, downloading, and reader-based uploads.
- Added Job Execution helpers for listing jobs, submitting code, retrieving job details, and reading logs.
- Added runnable examples for authentication flows, batch jobs, configuration, CAS table state, and the `viya-cli` example.

### Changed

- Reworked batch support into focused files and typed request/response structures.
- Made CAS table state operations require an explicit CAS server identifier.
- Improved request path escaping for user-controlled path parameters.

### Fixed

- Refreshed Viya tokens with the current request context.
- Changed token provider test failures that run in background goroutines from fatal assertions to non-fatal error reporting.

### Removed

- Removed `CAS_SERVER_NAME`; callers now pass the CAS server ID explicitly.
- Removed `(*Client).LoadCasLibTableToMemory`; use `(*Client).LoadCASTableToMemory`.
- Removed `(*Client).UnLoadCasLibTableInMemory`; use `(*Client).UnloadCASTableFromMemory`.
