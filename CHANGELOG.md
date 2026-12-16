# Changelog

## [0.10.0](https://github.com/payam-foundation/dotvpn-client/compare/v0.9.0...v0.10.0) (2026-12-16)


### Added

* Network test (netcheck) sealed reports ([#62](https://github.com/payam-foundation/dotvpn-client/issues/62)) ([50c43b8](https://github.com/payam-foundation/dotvpn-client/commit/50c43b8e392e667e8c11c04f29dc81b0a5fda494))

## [0.9.0](https://github.com/payam-foundation/dotvpn-client/compare/v0.8.0...v0.9.0) (2026-12-08)


### Features

* **desktop:** sync settings UI with Android and bump helper IPC ([#56](https://github.com/payam-foundation/dotvpn-client/issues/56)) ([1a96fbe](https://github.com/payam-foundation/dotvpn-client/commit/1a96fbef0a44ededa317422dd1079b7cb528d746))

## [0.8.0](https://github.com/payam-foundation/dotvpn-client/compare/v0.7.1...v0.8.0) (2026-12-08)


### ⚠ BREAKING CHANGES

* attach the tun only once the tunnel is connected ([#53](https://github.com/payam-foundation/dotvpn-client/issues/53))

### Bug Fixes

* attach the tun only once the tunnel is connected ([#53](https://github.com/payam-foundation/dotvpn-client/issues/53)) ([b6b47f5](https://github.com/payam-foundation/dotvpn-client/commit/b6b47f5df68310c70007da7fb15918bd0892129c))

## [0.7.1](https://github.com/payam-foundation/dotvpn-client/compare/v0.7.0...v0.7.1) (2026-12-06)


### Bug Fixes

* **client:** report an l4 relay as the via-relay hop ([#51](https://github.com/payam-foundation/dotvpn-client/issues/51)) ([9fd537f](https://github.com/payam-foundation/dotvpn-client/commit/9fd537f61ea9e8648c3adb93401ab48ab178e8cf))

## [0.7.0](https://github.com/payam-foundation/dotvpn-client/compare/v0.6.0...v0.7.0) (2026-12-04)


### Features

* **client:** enforce signed version policy and fail over from full servers ([#47](https://github.com/payam-foundation/dotvpn-client/issues/47)) ([e15b7cf](https://github.com/payam-foundation/dotvpn-client/commit/e15b7cf39322125e2b9d4d2231e42a01038dc8d4))

## [0.6.0](https://github.com/payam-foundation/dotvpn-client/compare/v0.5.0...v0.6.0) (2026-11-15)


### Features

* **client:** Settings toggle for relay size shaping ([#36](https://github.com/payam-foundation/dotvpn-client/issues/36)) ([75bfff6](https://github.com/payam-foundation/dotvpn-client/commit/75bfff6704646664609f91e7633395eedc662b68))

## [0.5.0](https://github.com/payam-foundation/dotvpn-client/compare/v0.4.0...v0.5.0) (2026-11-14)


### Features

* **client:** implement two-phase tiered connection racing ([#24](https://github.com/payam-foundation/dotvpn-client/issues/24)) ([9151ac3](https://github.com/payam-foundation/dotvpn-client/commit/9151ac36511085104b049d22b73fca60b1737051))
* **client:** roaming recovery and latency-ordered ladder ([#32](https://github.com/payam-foundation/dotvpn-client/issues/32)) ([849c87c](https://github.com/payam-foundation/dotvpn-client/commit/849c87c8bbf3aa1017120886f552d7f16e6f7b8b))
* sealed email problem reports and log ring scrubber ([#23](https://github.com/payam-foundation/dotvpn-client/issues/23)) ([8222a1a](https://github.com/payam-foundation/dotvpn-client/commit/8222a1a0275e902875f1c4f2add81e1eec59a355))


### Bug Fixes

* **desktop:** tidy Settings copy, boxes and apply notice ([#31](https://github.com/payam-foundation/dotvpn-client/issues/31)) ([016f5bf](https://github.com/payam-foundation/dotvpn-client/commit/016f5bfc19781631df0fc6b1cbd50f5f46179a34))

## [0.4.0](https://github.com/payam-foundation/dotvpn-client/compare/v0.3.0...v0.4.0) (2026-11-13)


### Features

* diagnostics, relay screen, ad slot, account helper and device seats ([#17](https://github.com/payam-foundation/dotvpn-client/issues/17)) ([3ce407d](https://github.com/payam-foundation/dotvpn-client/commit/3ce407d7f09830a2e75fc0ea7cde8dd6251840a4))

## [0.3.0](https://github.com/payam-foundation/dotvpn-client/compare/v0.2.0...v0.3.0) (2026-11-09)


### Features

* ship desktop GUI over a privileged helper ([#14](https://github.com/payam-foundation/dotvpn-client/issues/14)) ([25f5eb9](https://github.com/payam-foundation/dotvpn-client/commit/25f5eb9579d482ba690f81dbf5f45821a14092c8))


### Bug Fixes

* **tun:** adapt UDP forwarder to gVisor handled-bool API ([#16](https://github.com/payam-foundation/dotvpn-client/issues/16)) ([fe95ffa](https://github.com/payam-foundation/dotvpn-client/commit/fe95ffadc9331b0139efaf35414b227f7a5ab5fa))

## [0.2.0](https://github.com/payam-foundation/dotvpn-client/compare/v0.1.0...v0.2.0) (2026-11-07)


### Features

* print a coloured connected line in the CLI ([#10](https://github.com/payam-foundation/dotvpn-client/issues/10)) ([0241fa1](https://github.com/payam-foundation/dotvpn-client/commit/0241fa192c1548ecfca3d20f09cefefe6e66b620))


### Bug Fixes

* **deps:** bump dotvpn-wire to v0.2.1 and patch govulncheck findings ([#13](https://github.com/payam-foundation/dotvpn-client/issues/13)) ([606e39b](https://github.com/payam-foundation/dotvpn-client/commit/606e39b9284c4797458a9bd4f47855862f52de34))
