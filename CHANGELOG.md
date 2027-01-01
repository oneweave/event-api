# Changelog

## [2.19.2](https://github.com/oneweave/event-api/compare/v2.19.1...v2.19.2) (2027-01-01)


### Bug Fixes

* make buildId optional on artifact.release.{created,updated}.v1 ([4d87cac](https://github.com/oneweave/event-api/commit/4d87cacc509ee887acba6ec7ea3560f61da1530d))

## [2.19.1](https://github.com/oneweave/event-api/compare/v2.19.0...v2.19.1) (2027-01-01)


### Bug Fixes

* remove recipient-owned IDs from *.requested.v1 event payloads ([e049092](https://github.com/oneweave/event-api/commit/e049092210f74f8688e54c4773f165209119861e))
* **validator:** block .svc repository host suffix for SSRF parity ([2fdba70](https://github.com/oneweave/event-api/commit/2fdba702272c3aa9e129bdefcde4639ed37d4694))

## [2.19.0](https://github.com/oneweave/event-api/compare/v2.18.0...v2.19.0) (2026-12-29)


### Features

* add deployment removal event channels and schemas ([e4ba991](https://github.com/oneweave/event-api/commit/e4ba9918fa1e84b45f52bf2f58ca45d448ed04b6))
* **infra:** simplify infra request pubsubTopics to string array ([c73748e](https://github.com/oneweave/event-api/commit/c73748ecc811e9507e6f64d3df215008eaaebc4a))
* **infra:** simplify infra request pubsubTopics to string array ([2345f91](https://github.com/oneweave/event-api/commit/2345f9114ee1cbf2c8f2245be91979d7d2f8bf04))

## [2.18.0](https://github.com/oneweave/event-api/compare/v2.17.0...v2.18.0) (2026-12-29)


### Features

* **infra-management:** add infra.update.v1, infra.removal.v1, and liveness event contracts ([d91588f](https://github.com/oneweave/event-api/commit/d91588faf139bd727d67868990d24d7352431520))
* **infra:** add infra.removal.*.v1 event contracts ([17f8433](https://github.com/oneweave/event-api/commit/17f843384dffda4b72abd997eb5b5c314f423d52))
* **infra:** add infra.update.*.v1 and infra-management liveness events ([aef76f7](https://github.com/oneweave/event-api/commit/aef76f7224ee98136a96b7881088af989ab4a63d))

## [2.17.0](https://github.com/oneweave/event-api/compare/v2.16.0...v2.17.0) (2026-12-29)


### Features

* add artifact.deleted.v1 event contract ([e084ba9](https://github.com/oneweave/event-api/commit/e084ba9e6d0acb1334013589fdbc7831acc1e9c2))
* **release:** add artifact.deleted.v1 event contract ([7dc3dd0](https://github.com/oneweave/event-api/commit/7dc3dd0cd1e2945f20e66be067b496e2a8d0f0cb))

## [2.16.0](https://github.com/oneweave/event-api/compare/v2.15.0...v2.16.0) (2026-12-28)


### Features

* add optional buildStrategy to ReleaseSource schema ([#92](https://github.com/oneweave/event-api/issues/92)) ([85dc2b6](https://github.com/oneweave/event-api/commit/85dc2b64fcbd447da8f511c8d51b8ffbc167fa7f))
* **release-source:** add optional buildStrategy enum ([a8f087f](https://github.com/oneweave/event-api/commit/a8f087f13410c60b2401ae2abfda92e3d77ae700))


### Bug Fixes

* **validator:** enforce default HTTPS port 443 in isSafeRepoURL ([ddd3169](https://github.com/oneweave/event-api/commit/ddd3169820825f24522ac0bc7eb2e784613e1b6d))
* **validator:** enforce default HTTPS port 443 in isSafeRepoURL ([#93](https://github.com/oneweave/event-api/issues/93)) ([6e9aa37](https://github.com/oneweave/event-api/commit/6e9aa37620228e4e6613c40eb7e89dc9c2e465a7))

## [2.15.0](https://github.com/oneweave/event-api/compare/v2.14.0...v2.15.0) (2026-12-27)


### Features

* add manifestOverlayPaths, baseManifest, and manifestOverlays to AsyncAPI schemas ([6001151](https://github.com/oneweave/event-api/commit/6001151e99798fae5054e79e6522d27b6d5537df))
* add YAML manifest overlay fields to build and release event schemas ([a0a5a38](https://github.com/oneweave/event-api/commit/a0a5a384e3d122d33b1715f0da902e788eeb97f2))


### Bug Fixes

* address PR [#90](https://github.com/oneweave/event-api/issues/90) review feedback on manifest overlay schema and validation ([df9332e](https://github.com/oneweave/event-api/commit/df9332ec5a3162953fb4cbc396b1c2ae97b0d2a6))

## [2.14.0](https://github.com/oneweave/event-api/compare/v2.13.0...v2.14.0) (2026-12-27)


### Features

* allow git+https protocol in ReleaseSourceRepository ([67ebe81](https://github.com/oneweave/event-api/commit/67ebe81704c8d96f95435486e6ab712fa4f56489))
* allow git+https protocol in ReleaseSourceRepository ([63d2dea](https://github.com/oneweave/event-api/commit/63d2dead2d4a7ed9eecc3b37df90f380e755c56f))
* **controller:** add controller.deployment.started.v1 event ([587764b](https://github.com/oneweave/event-api/commit/587764bc5331932826ce426473b99d165bbdc3f1))
* restrict ReleaseSourceRepository protocol to https and git+https ([b6782a2](https://github.com/oneweave/event-api/commit/b6782a2fe56c3d8b34ee63447f603f3ad911022f))

## [2.13.0](https://github.com/oneweave/event-api/compare/v2.12.0...v2.13.0) (2026-12-25)


### Features

* **release:** add artifact and release fact event schemas and actor envelope extension ([bd2de9b](https://github.com/oneweave/event-api/commit/bd2de9b3d4b2bd2dd7ef23c56f87297733ccc1ec))
* **release:** add restricted artifact and release fact event contracts and actor envelope extension ([d958892](https://github.com/oneweave/event-api/commit/d9588928cfecb361916ac603fb05efb58b6df071))


### Bug Fixes

* address PR review findings for actor validation, ref enum omitnil, and tests ([30df0f7](https://github.com/oneweave/event-api/commit/30df0f75952e52a58603285ab1504a7048e239b7))

## [2.12.0](https://github.com/oneweave/event-api/compare/v2.11.0...v2.12.0) (2026-12-25)


### Features

* refactor manifest interfaces into nested spec and inline blocks ([8b0a412](https://github.com/oneweave/event-api/commit/8b0a4125a2decc607803c3fce34a5bbc34a2de28))
* **vcs:** add VCS webhook and liveness event domain ([cc1bb25](https://github.com/oneweave/event-api/commit/cc1bb25a557ba7797adc8f62f255d786716debc9))


### Bug Fixes

* restore workflow body and trigger on main, release branches, and PRs to main [skip ci] ([935069c](https://github.com/oneweave/event-api/commit/935069c8fdfc3ca7fd7ba977d55bcce3fbebe21c))
* restore workflow body and trigger on main, release branches, and PRs to main [skip ci] ([0f0db60](https://github.com/oneweave/event-api/commit/0f0db605ca958a214113b0d0a87b0c294829466e))
* **security:** harden VCS event validation, channels, and repo URL checks ([a0016ea](https://github.com/oneweave/event-api/commit/a0016eafe9314ecac10f14f3b4516e211c3bb0fa))

## [2.11.0](https://github.com/oneweave/event-api/compare/v2.10.0...v2.11.0) (2026-12-23)


### Features

* **build:** add required artifactDisplayName to ArtifactBuildRequestedData ([1f6b5cf](https://github.com/oneweave/event-api/commit/1f6b5cf1ffb6b9891d56ff6631cb7896da3f959a))
* **build:** add required artifactDisplayName to ArtifactBuildRequestedData ([2356a37](https://github.com/oneweave/event-api/commit/2356a377d208eacc1426495ea3335790650455ce))


### Bug Fixes

* **schema:** enforce full RFC 1123 DNS label bounds in service-manifest schema ([d9a7b9e](https://github.com/oneweave/event-api/commit/d9a7b9e23f08b665e9feb12d3afd96e13f961f76))

## [2.10.0](https://github.com/oneweave/event-api/compare/v2.9.0...v2.10.0) (2026-12-20)


### Features

* **lib,schemas:** unify manifest schemas, SemVer constraints, and contract-ref validation ([bbd2212](https://github.com/oneweave/event-api/commit/bbd2212b56baeb3de9188422d79b3c14a727de8d))
* **lib,schemas:** unify manifest schemas, SemVer constraints, and contract-ref validation ([4ba881a](https://github.com/oneweave/event-api/commit/4ba881a5ef044dc2b2efa5db1038099e6e5d7da6))


### Bug Fixes

* **lib,schemas:** address PR review findings on contract refs and SemVer pattern ([a4b0d69](https://github.com/oneweave/event-api/commit/a4b0d6984cfcfed3773a18d62ddf82c17cd06563))

## [2.9.0](https://github.com/oneweave/event-api/compare/v2.8.0...v2.9.0) (2026-12-19)


### Features

* **manifest:** add optional ServiceProfile to manifest spec ([9d910f8](https://github.com/oneweave/event-api/commit/9d910f8763550a4f6476386c31fdc22f2b8473bb))

## [2.8.0](https://github.com/oneweave/event-api/compare/v2.7.0...v2.8.0) (2026-12-19)


### Features

* **build:** add required artifactId to ArtifactBuildRequestedData ([f06f84d](https://github.com/oneweave/event-api/commit/f06f84d337ef88a767606c7b16d80b95784d3829))
* **build:** add required artifactId to ArtifactBuildRequestedData ([dbb12c0](https://github.com/oneweave/event-api/commit/dbb12c080bd9d43d4a396c1c152713216b81716e))
* **lib:** embed service-manifest JSON Schema validation in ParseAndConvertManifest ([f859ed3](https://github.com/oneweave/event-api/commit/f859ed3d54cb52ced10e2a6c3e9875c068ee08b7))
* **lib:** embed service-manifest JSON Schema validation in ParseAndConvertManifest ([dbf050b](https://github.com/oneweave/event-api/commit/dbf050bcee6fdb27cc1fc4276f906debe9db649e))


### Bug Fixes

* **lib:** make spec.interfaces and spec.dependencies optional and infer empty arrays ([12a0b30](https://github.com/oneweave/event-api/commit/12a0b309296a6a17cc3414f1d934652a8fe7eead))

## [2.7.0](https://github.com/oneweave/event-api/compare/v2.6.0...v2.7.0) (2026-12-17)


### Features

* **broker:** align broker update event payloads with releaseId ([54ba971](https://github.com/oneweave/event-api/commit/54ba971c29d5ee8ece81374143078b5d54f96914))

## [2.6.0](https://github.com/oneweave/event-api/compare/v2.5.0...v2.6.0) (2026-12-17)


### Features

* **controller:** replace controller.update.* with controller.deployment.* events ([3625e7b](https://github.com/oneweave/event-api/commit/3625e7bbacc111ffa0079277933445e448ee2b10))
* **controller:** replace controller.update.* with controller.deployment.* events ([350bd3b](https://github.com/oneweave/event-api/commit/350bd3bd59fc9fb3e6aae996f6ca5bf59694d8ed))

## [2.5.0](https://github.com/oneweave/event-api/compare/v2.4.0...v2.5.0) (2026-12-17)


### Features

* **registry:** add registry.service.{available,updated,unavailable}.v1 events ([242a918](https://github.com/oneweave/event-api/commit/242a918ae945311a15649a43528e561a58dfcd65))
* **registry:** add registry.service.{available,updated,unavailable}.v1 events ([69cc979](https://github.com/oneweave/event-api/commit/69cc979a76a60c382fee9736e63445f3e25fbf5f))
* **registry:** narrow to updated (with version) and retired events ([e6fc848](https://github.com/oneweave/event-api/commit/e6fc848033664d88086bb6380e9e04ea285267e9))

## [2.4.0](https://github.com/oneweave/event-api/compare/v2.3.0...v2.4.0) (2026-12-16)


### Features

* vendor spec schemas and align event-api v2 models ([fcb5430](https://github.com/oneweave/event-api/commit/fcb5430768dccb62099b8084bd36a1931c6b1a09))


### Bug Fixes

* **asyncapi:** keep contract wire-compatible while enforcing tenantid and dependency version validation ([8a558d9](https://github.com/oneweave/event-api/commit/8a558d9bbdf291f1ba993adfa62ed7476829b08c))
* **models:** restore linux/amd64 enum constraint on ReleaseTarget.Platform ([5cf9616](https://github.com/oneweave/event-api/commit/5cf96169f828b49d96d1521f82fc48591d2ad28b))

## [2.3.0](https://github.com/oneweave/event-api/compare/v2.2.0...v2.3.0) (2026-12-16)


### Features

* **manifest:** add manifest validator tags, SemVer, and ParseAndValidateEnvelope ([708a27c](https://github.com/oneweave/event-api/commit/708a27c019695b62e22bb68cd272d27d0c26fcc7))


### Bug Fixes

* **manifest:** keep asyncapi.yaml wire-compatible while enforcing governance validation ([612f8cb](https://github.com/oneweave/event-api/commit/612f8cbda04e45106a57d4a403050afcaa8f3e30))
* **manifest:** reject untrimmed semver in validator and remove documentation annotation ([5a0d801](https://github.com/oneweave/event-api/commit/5a0d801550a458c11d8c8cc85b807bb2d91365a2))
* **validator:** parse and validate bracketed hosts in SCP-style SSH URLs ([3d40700](https://github.com/oneweave/event-api/commit/3d40700fc8b158d2fd1764b61fa2967394780262))
* **validator:** parse and validate bracketed hosts in SCP-style SSH URLs ([5aa7a21](https://github.com/oneweave/event-api/commit/5aa7a21575944beda76b90bd8414b154a227c45a))

## [2.2.0](https://github.com/oneweave/event-api/compare/v2.1.0...v2.2.0) (2026-12-15)


### Features

* **manifest:** add manifest validator tags, SemVer, and ParseAndValidateEnvelope ([708a27c](https://github.com/oneweave/event-api/commit/708a27c019695b62e22bb68cd272d27d0c26fcc7))
* schema-first AsyncAPI Go code generation with hardened runtime and CI drift gate ([d4d1b82](https://github.com/oneweave/event-api/commit/d4d1b825f7b77b15d2436b21217472a98b18fcf8))
* schema-first AsyncAPI Go code generation with hardened runtime and CI drift gate ([4ebcac4](https://github.com/oneweave/event-api/commit/4ebcac447351da58b33e2502b4e6f0ac1e454bef))


### Bug Fixes

* **codegen:** preserve post-dive required validator tag ([f4b9b47](https://github.com/oneweave/event-api/commit/f4b9b47acbaaefbb741cff1ad4febb7fe5910c05))
* **codegen:** use tagged switches to satisfy staticcheck QF1003 ([5119bc2](https://github.com/oneweave/event-api/commit/5119bc2af17091052bf9c3e2a7904865b07a17ab))
* **manifest:** keep asyncapi.yaml wire-compatible while enforcing governance validation ([612f8cb](https://github.com/oneweave/event-api/commit/612f8cbda04e45106a57d4a403050afcaa8f3e30))
* **manifest:** reject untrimmed semver in validator and remove documentation annotation ([5a0d801](https://github.com/oneweave/event-api/commit/5a0d801550a458c11d8c8cc85b807bb2d91365a2))
* **manifest:** remove legacy ow-tenant-unpriviledged-service platformProfile ([10c745d](https://github.com/oneweave/event-api/commit/10c745d57a7b575a12c1cf127899ddecaee0f275))

## [2.2.0](https://github.com/oneweave/event-api/compare/v2.1.0...v2.2.0) (2026-12-15)


### Features

* schema-first AsyncAPI Go code generation with hardened runtime and CI drift gate ([d4d1b82](https://github.com/oneweave/event-api/commit/d4d1b825f7b77b15d2436b21217472a98b18fcf8))
* schema-first AsyncAPI Go code generation with hardened runtime and CI drift gate ([4ebcac4](https://github.com/oneweave/event-api/commit/4ebcac447351da58b33e2502b4e6f0ac1e454bef))


### Bug Fixes

* **codegen:** preserve post-dive required validator tag ([f4b9b47](https://github.com/oneweave/event-api/commit/f4b9b47acbaaefbb741cff1ad4febb7fe5910c05))
* **codegen:** use tagged switches to satisfy staticcheck QF1003 ([5119bc2](https://github.com/oneweave/event-api/commit/5119bc2af17091052bf9c3e2a7904865b07a17ab))
* **manifest:** remove legacy ow-tenant-unpriviledged-service platformProfile ([10c745d](https://github.com/oneweave/event-api/commit/10c745d57a7b575a12c1cf127899ddecaee0f275))

## [2.1.0](https://github.com/oneweave/event-api/compare/v2.0.0...v2.1.0) (2026-12-14)


### Features

* **lib:** harden envelope helpers with subject propagation, sibling cloning, and canonical dataschema fallback ([6be63d2](https://github.com/oneweave/event-api/commit/6be63d28f0dd4d51dc7b587b2e4307a16c24d19d))
* **lib:** harden envelope helpers with subject propagation, sibling cloning, and canonical dataschema fallback ([ee5e190](https://github.com/oneweave/event-api/commit/ee5e190adaefebb28dd597452aa65139b043538d))
* **manifest:** add optional openApiRef and asyncApiRef fields ([9bb7316](https://github.com/oneweave/event-api/commit/9bb7316fefacf34972d34fe7deb19da7cbafe0a4))

## [2.0.0](https://github.com/oneweave/event-api/compare/v1.25.0...v2.0.0) (2026-12-14)


### ⚠ BREAKING CHANGES

* port PR #36 validation fixes and align SourceRevisionRef pointer
* align Go models and envelope with AsyncAPI contract and parity tests

### Features

* align Go models and envelope with AsyncAPI contract and parity tests ([bb97c50](https://github.com/oneweave/event-api/commit/bb97c50ce10e82fb187da9f6e6bde5891e22bf53))
* harden dual-model manifest pipeline, fix BSON inline, and align AsyncAPI ([e546487](https://github.com/oneweave/event-api/commit/e5464873921e5afaab9c1679019898af8a7c5578))
* port PR [#36](https://github.com/oneweave/event-api/issues/36) validation fixes and align SourceRevisionRef pointer ([8955d86](https://github.com/oneweave/event-api/commit/8955d860c1062b30021258bb4dc4cfd8e0b77461))


### Bug Fixes

* **lib:** fix validation bugs, envelope constructors, and add negative tests ([c23327b](https://github.com/oneweave/event-api/commit/c23327b298bb9c03f5553a97cc90432c1dbd72e9))

## [1.25.0](https://github.com/oneweave/event-api/compare/v1.24.0...v1.25.0) (2026-07-25)


### Features

* add platform profile ([3bab561](https://github.com/oneweave/event-api/commit/3bab5610632e3d2f7eadaf258abb26f037d1a2f2))

## [1.24.0](https://github.com/oneweave/event-api/compare/v1.23.0...v1.24.0) (2026-07-21)


### Features

* support secrets as env vars ([134e778](https://github.com/oneweave/event-api/commit/134e778b07d2817f2ac6da54e15b447801f971ee))
* support secrets as env vars ([a5b243d](https://github.com/oneweave/event-api/commit/a5b243d625760750c03d5cc78597332c8aa2aaa6))

## [1.23.0](https://github.com/oneweave/event-api/compare/v1.18.0...v1.23.0) (2026-07-21)


### Features

* add artifact source type ([b6752c5](https://github.com/oneweave/event-api/commit/b6752c5ee765828963d3a12b272c8f48f796d3f7))
* add builder method for event subject ([fcc8149](https://github.com/oneweave/event-api/commit/fcc8149fbcf49000d5f8e645d7ffb3c52f10b17f))
* add kind property to manifest ([6b22e9a](https://github.com/oneweave/event-api/commit/6b22e9a069ed357a06851d2ce93112320e9fdfd8))
* add liveness events ([a6fd964](https://github.com/oneweave/event-api/commit/a6fd964aff5069b0626d5e5fb8aaae7b7e1b9025))
* add manifest to controller update event ([623e067](https://github.com/oneweave/event-api/commit/623e06708692e8bc3c3f604692132ebaa06cd8d1))
* ensure arrays are serialized also when empty ([1adfaff](https://github.com/oneweave/event-api/commit/1adfaffe76cc5465296157eb9a04b08494e85e43))
* update controller update succeeded event ([f478c97](https://github.com/oneweave/event-api/commit/f478c973a16a446250cbf3bbd6bf528468566ae8))
* update manifest ([c10a4dc](https://github.com/oneweave/event-api/commit/c10a4dc069dc3d04026219fb6996e2e9ec8882fe))
* update schema and structs ([4e36fef](https://github.com/oneweave/event-api/commit/4e36fefd5d06e5b2154c8bcc40df847d24032fb6))
* use internal and external manifests ([d0e0c96](https://github.com/oneweave/event-api/commit/d0e0c967b49eb6acbc0cdcbc400981fc69b45d0c))


### Bug Fixes

* add manifest to controller update request ([a813e56](https://github.com/oneweave/event-api/commit/a813e56c1f468c2a57a98cde18c75efa2a4b7e3d))


### Miscellaneous Chores

* trigger release ([acb2bfe](https://github.com/oneweave/event-api/commit/acb2bfec7eff02a757cf118aa107542bf1ee6e22))

## [1.22.0](https://github.com/oneweave/event-api/compare/v1.21.0...v1.22.0) (2026-07-19)


### Features

* add artifact source type ([3d75828](https://github.com/oneweave/event-api/commit/3d75828ea285354caebf35041dac5a29d2d30b45))
* ensure arrays are serialized also when empty ([0682ecb](https://github.com/oneweave/event-api/commit/0682ecbf6fa19761eed2735dd08f6eabef6b51f8))

## [1.21.0](https://github.com/oneweave/event-api/compare/v1.20.0...v1.21.0) (2026-07-01)


### Features

* add liveness events ([145f4cf](https://github.com/oneweave/event-api/commit/145f4cf1cd31b57714a70e435ce60f3a0317d14c))
* update schema and structs ([d348d64](https://github.com/oneweave/event-api/commit/d348d643d89e70553b054bd907634b8aac465247))

## [1.20.0](https://github.com/oneweave/event-api/compare/v1.19.1...v1.20.0) (2026-06-26)


### Features

* add manifest to controller update event ([dac4056](https://github.com/oneweave/event-api/commit/dac4056b1bece05da11d9a376a67375491f0c8d5))

## [1.19.1](https://github.com/oneweave/event-api/compare/v1.19.0...v1.19.1) (2026-06-26)


### Bug Fixes

* add manifest to controller update request ([b0a8eab](https://github.com/oneweave/event-api/commit/b0a8eab0f56ee1d00f48c13ce31b85a23eb5bef9))

## [1.19.0](https://github.com/oneweave/event-api/compare/v1.18.0...v1.19.0) (2026-06-26)


### Features

* add builder method for event subject ([fcc8149](https://github.com/oneweave/event-api/commit/fcc8149fbcf49000d5f8e645d7ffb3c52f10b17f))
* update controller update succeeded event ([f478c97](https://github.com/oneweave/event-api/commit/f478c973a16a446250cbf3bbd6bf528468566ae8))

## [1.18.0](https://github.com/oneweave/event-api/compare/v1.17.0...v1.18.0) (2026-06-22)


### Features

* add method to create envelope from an existing envelope ([e6fe541](https://github.com/oneweave/event-api/commit/e6fe54139665a94512cdc33a3f1ebfdede595c68))
* update cloud event building ([e386983](https://github.com/oneweave/event-api/commit/e386983718831c76e5ac1d75f6dfd529e36cb7cf))

## [1.17.0](https://github.com/oneweave/event-api/compare/v1.16.0...v1.17.0) (2026-06-22)


### Features

* update controller update events ([3a179f1](https://github.com/oneweave/event-api/commit/3a179f1215d5b514f78378d35053c5574bf478d7))

## [1.16.0](https://github.com/oneweave/event-api/compare/v1.15.0...v1.16.0) (2026-06-22)


### Features

* add cloud event builder ([55c89ed](https://github.com/oneweave/event-api/commit/55c89ed9b3313254727131ef3575732450589e58))

## [1.15.0](https://github.com/oneweave/event-api/compare/v1.14.0...v1.15.0) (2026-06-21)


### Features

* add tenant status enum ([d196913](https://github.com/oneweave/event-api/commit/d196913b735cbf34260c42bf6cb29a27e1a05e67))

## [1.14.0](https://github.com/oneweave/event-api/compare/v1.13.0...v1.14.0) (2026-06-21)


### Features

* add tenant events and data ([fd4b25c](https://github.com/oneweave/event-api/commit/fd4b25ce6c1728ede1158fe6eee4f5ba146b3aee))

## [1.13.0](https://github.com/oneweave/event-api/compare/v1.12.0...v1.13.0) (2026-06-21)


### Features

* remove artifact id, not needed ([799df78](https://github.com/oneweave/event-api/commit/799df786168f6fe1d84dfe9a13f69d646d471c34))
* remove duplicated fields from build event data ([d138f60](https://github.com/oneweave/event-api/commit/d138f60813d7984fcd527044ef9f74a2605a9a9d))

## [1.12.0](https://github.com/oneweave/event-api/compare/v1.11.1...v1.12.0) (2026-06-21)


### Features

* add fn to parse and validate ([a9fdacf](https://github.com/oneweave/event-api/commit/a9fdacf2d2fe204bc9dd8fe77d138b26fb865eee))
* use our event-id instead of uuids ([7616ca3](https://github.com/oneweave/event-api/commit/7616ca3a0d69e585d907b97095f273a507f6175f))

## [1.11.1](https://github.com/oneweave/event-api/compare/v1.11.0...v1.11.1) (2026-06-21)


### Bug Fixes

* add missing release fields to build succeeded ([5e3def4](https://github.com/oneweave/event-api/commit/5e3def47b13e3bc5ad88a4a7fbbf3580ed8f102c))

## [1.11.0](https://github.com/oneweave/event-api/compare/v1.10.0...v1.11.0) (2026-06-21)


### Features

* add artifact build request ([053c3dd](https://github.com/oneweave/event-api/commit/053c3dd2b86d506cfe6e94963d657bd79a87e5c9))
* update asyncapi spec ([c0c003e](https://github.com/oneweave/event-api/commit/c0c003e3c8d742bd10a5aabbd04b06ea58daf613))
* update event payloads ([3d7bed4](https://github.com/oneweave/event-api/commit/3d7bed4502c8ffeec17c91b341bb42a5ec7b0bbb))

## [1.10.0](https://github.com/oneweave/event-api/compare/v1.9.0...v1.10.0) (2026-06-16)


### Features

* set default for manifest file ([984c74c](https://github.com/oneweave/event-api/commit/984c74cb9431fb3cafca020f596c02f2792fe66f))


### Bug Fixes

* remove broken validators ([4ed9a41](https://github.com/oneweave/event-api/commit/4ed9a41dde7d898b57ad6118db978d07366ee5cd))

## [1.9.0](https://github.com/oneweave/event-api/compare/v1.8.0...v1.9.0) (2026-06-16)


### Features

* improve validation ([652c63f](https://github.com/oneweave/event-api/commit/652c63fb693b45a18989553a1fa88544c3fcfaae))

## [1.8.0](https://github.com/oneweave/event-api/compare/v1.7.0...v1.8.0) (2026-06-16)


### Features

* add min and max replica configuration ([872bea5](https://github.com/oneweave/event-api/commit/872bea5ce813e1b2d0aa4b916b48bd96c214c1dc))


### Bug Fixes

* remove dive tags from structs ([1f23dfb](https://github.com/oneweave/event-api/commit/1f23dfbac055ff66a7002241225064fa387ce478))

## [1.7.0](https://github.com/oneweave/event-api/compare/v1.6.0...v1.7.0) (2026-06-14)


### Features

* update broker event names and data ([8bcf1fb](https://github.com/oneweave/event-api/commit/8bcf1fbe44dd97224c67b7bcc274aff7d871d56e))

## [1.6.0](https://github.com/oneweave/event-api/compare/v1.5.0...v1.6.0) (2026-06-14)


### Features

* add broker and controller events ([9566cda](https://github.com/oneweave/event-api/commit/9566cdaa205d1fb34889db425e371bee1c1350ef))

## [1.5.0](https://github.com/oneweave/event-api/compare/v1.4.1...v1.5.0) (2026-06-13)


### Features

* add build info to build events ([0cd1cbe](https://github.com/oneweave/event-api/commit/0cd1cbe7d1eb1644576040c2ef31d7d14b27258a))
* add release events and data ([66a1fa4](https://github.com/oneweave/event-api/commit/66a1fa46d3f4eae8b221619f580ec7f99b59e01c))
* remove source revision fields, add release id ([fe73b5a](https://github.com/oneweave/event-api/commit/fe73b5aee1b17df45d62a6b0a43d201036a54bd3))

## [1.4.1](https://github.com/oneweave/event-api/compare/v1.4.0...v1.4.1) (2026-06-08)


### Bug Fixes

* ensure we return a pull target array ([50a3a58](https://github.com/oneweave/event-api/commit/50a3a58d061e963933af6244a4a5f7f5347c5555))

## [1.4.0](https://github.com/oneweave/event-api/compare/v1.3.0...v1.4.0) (2026-06-08)


### Features

* add helper for pull target from push target creation ([495de05](https://github.com/oneweave/event-api/commit/495de05d291570c4dbe3a08236399a0498934aae))

## [1.3.0](https://github.com/oneweave/event-api/compare/v1.2.0...v1.3.0) (2026-06-08)


### Features

* ensure we use cloudevent v2 sdk apis ([f0842a8](https://github.com/oneweave/event-api/commit/f0842a8a2d316c5a49ad6e35eccd2ee16c1caf49))

## [1.2.0](https://github.com/oneweave/event-api/compare/v1.1.0...v1.2.0) (2026-06-08)


### Features

* add function to create envelope from cloud event ([58007ca](https://github.com/oneweave/event-api/commit/58007ca9bf200eb9697f07618d23284c823914e1))

## [1.1.0](https://github.com/oneweave/event-api/compare/v1.0.0...v1.1.0) (2026-06-08)


### Features

* rename method ([0c540c5](https://github.com/oneweave/event-api/commit/0c540c5ecbd6be71dc79fbbbf768208a83ec2b06))

## 1.0.0 (2026-06-08)


### Features

* add async api components ([677923c](https://github.com/oneweave/event-api/commit/677923c8ef6c75fa0d8f795c3f471932d5c0d099))
