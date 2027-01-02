# Changelog

## [v0.6.0](https://github.com/ostendorf-cloud/burnlink/compare/v0.5.0...v0.6.0) (2027-01-02)

### Breaking Changes

- **api:** serve the API on a host of its own ([#52](https://github.com/ostendorf-cloud/burnlink/pull/52))

## [v0.5.0](https://github.com/ostendorf-cloud/burnlink/compare/v0.4.0...v0.5.0) (2027-01-02)

### Features

- **app:** center public pages and check filled layouts in both themes ([#49](https://github.com/ostendorf-cloud/burnlink/pull/49))

### Bug Fixes

- **deps:** update ui to 0.21.0 ([#51](https://github.com/ostendorf-cloud/burnlink/pull/51))

## [v0.4.0](https://github.com/ostendorf-cloud/burnlink/compare/v0.3.1...v0.4.0) (2027-01-01)

### Features

- **web:** show the Burnlink version beside the legal links ([#31](https://github.com/ostendorf-cloud/burnlink/pull/31))

### Bug Fixes

- **imprint:** show the consumer dispute resolution note ([#48](https://github.com/ostendorf-cloud/burnlink/pull/48))
- **app:** let users remove an attached file ([#46](https://github.com/ostendorf-cloud/burnlink/pull/46))
- **deps:** update vue-router to v5.7.7 ([#45](https://github.com/ostendorf-cloud/burnlink/pull/45))
- **app:** wrap long download names and handle denied clipboard access ([#43](https://github.com/ostendorf-cloud/burnlink/pull/43))
- read chart test images from source and adopt Renovate preset ([#40](https://github.com/ostendorf-cloud/burnlink/pull/40))
- **deps:** update minor and patch updates ([#38](https://github.com/ostendorf-cloud/burnlink/pull/38))
- **docs:** refresh navigation after a language switch ([#34](https://github.com/ostendorf-cloud/burnlink/pull/34))
- use Burnlink in product copy and guard landing content ([#33](https://github.com/ostendorf-cloud/burnlink/pull/33))

## [v0.3.1](https://github.com/ostendorf-cloud/burnlink/compare/v0.3.0...v0.3.1) (2026-12-26)

### Bug Fixes

- **app:** omit the provider name from the hosting section ([#29](https://github.com/ostendorf-cloud/burnlink/pull/29))

## [v0.3.0](https://github.com/ostendorf-cloud/burnlink/compare/v0.2.0...v0.3.0) (2026-12-26)

### Features

- **app:** take the header, footer and legal pages from ui ([#27](https://github.com/ostendorf-cloud/burnlink/pull/27))

## [v0.2.0](https://github.com/ostendorf-cloud/burnlink/compare/v0.1.0...v0.2.0) (2026-12-26)

### Features

- tell the sender once when a secret is opened ([#24](https://github.com/ostendorf-cloud/burnlink/pull/24))
- **cli:** add burnlink, a command line client for secret links ([#23](https://github.com/ostendorf-cloud/burnlink/pull/23))
- add a request link to receive a secret ([#21](https://github.com/ostendorf-cloud/burnlink/pull/21))

### Bug Fixes

- **app:** store the color mode only after a choice ([#26](https://github.com/ostendorf-cloud/burnlink/pull/26))
- **app:** never store the key of a link, set no cookie before a choice ([#25](https://github.com/ostendorf-cloud/burnlink/pull/25))
- **app:** keep the secret link out of the session storage ([#20](https://github.com/ostendorf-cloud/burnlink/pull/20))
- stop the signature check when it could not check the commits ([#19](https://github.com/ostendorf-cloud/burnlink/pull/19))
- write the German texts of the app and the docs again ([#18](https://github.com/ostendorf-cloud/burnlink/pull/18))
- **api:** forget idle clients and keep to the contract ([#16](https://github.com/ostendorf-cloud/burnlink/pull/16))
- **release:** stop on an unclear image lookup and a route without parent ([#15](https://github.com/ostendorf-cloud/burnlink/pull/15))
- **app:** never spend or lose a link that cannot be shown ([#14](https://github.com/ostendorf-cloud/burnlink/pull/14))
- **ratelimit:** count IPv6 per /64 and cap the memory of Valkey ([#12](https://github.com/ostendorf-cloud/burnlink/pull/12))

## v0.1.0 (2026-12-21)

### Features

- **docs:** add the docs site for docs.burnlink.de ([#11](https://github.com/ostendorf-cloud/burnlink/pull/11))
- **app:** take the legal footer links from run-time settings ([#10](https://github.com/ostendorf-cloud/burnlink/pull/10))
- **app:** keep the secret id out of the request path ([#7](https://github.com/ostendorf-cloud/burnlink/pull/7))
- **app:** use /en-US and /de-DE as locale paths ([#5](https://github.com/ostendorf-cloud/burnlink/pull/5))
- **chart:** add the Helm chart and its OCI release ([#3](https://github.com/ostendorf-cloud/burnlink/pull/3))
- rebuild burnlink.de on the new stack ([#1](https://github.com/ostendorf-cloud/burnlink/pull/1))

### Bug Fixes

- **ci:** wait for node and service accounts in chart-install ([#6](https://github.com/ostendorf-cloud/burnlink/pull/6))
