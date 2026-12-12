# Changelog

## v0.1.0 (2026-12-12)

### Breaking Changes

- **chart:** serve metrics on their own Service and fill the operator ([#151](https://github.com/ostendorf-cloud/burnlink/pull/151))

### Features

- **web:** show a status line when a legal page has no operator ([#154](https://github.com/ostendorf-cloud/burnlink/pull/154))
- **web:** show optional operator fields on the legal pages ([#148](https://github.com/ostendorf-cloud/burnlink/pull/148))
- export business and HTTP metrics ([#146](https://github.com/ostendorf-cloud/burnlink/pull/146))
- **config:** read the operator facts from the deployment ([#140](https://github.com/ostendorf-cloud/burnlink/pull/140))
- **chart:** add ServiceMonitor and always admit the admin port scraper ([#136](https://github.com/ostendorf-cloud/burnlink/pull/136))
- **chart:** validate trusted proxies and limit ingress ([#124](https://github.com/ostendorf-cloud/burnlink/pull/124))
- **notify:** sign the redeem webhook with one operator key ([#117](https://github.com/ostendorf-cloud/burnlink/pull/117))
- **chart:** drop the public 443 egress rule when the webhook is off ([#116](https://github.com/ostendorf-cloud/burnlink/pull/116))
- add an operator switch for the redeem webhook ([#114](https://github.com/ostendorf-cloud/burnlink/pull/114))
- **chart:** render the NetworkPolicy through ostendorf-netpol ([#108](https://github.com/ostendorf-cloud/burnlink/pull/108))
- **chart:** add values for the pickup mail ([#102](https://github.com/ostendorf-cloud/burnlink/pull/102))
- **notify:** count the mail budget in the store for all pods ([#104](https://github.com/ostendorf-cloud/burnlink/pull/104))
- **notify:** mail a pickup notice when a secret is opened ([#98](https://github.com/ostendorf-cloud/burnlink/pull/98))
- **web:** check a secret before the reveal and finish the keyboard flow ([#90](https://github.com/ostendorf-cloud/burnlink/pull/90))
- **cli:** send and open a secret from the terminal ([#91](https://github.com/ostendorf-cloud/burnlink/pull/91))
- **notify:** tell a sender when a secret was redeemed ([#84](https://github.com/ostendorf-cloud/burnlink/pull/84))
- **web:** share and reveal a secret end to end in the browser ([#55](https://github.com/ostendorf-cloud/burnlink/pull/55))
- **web:** give burnlink its own generated palette ([#50](https://github.com/ostendorf-cloud/burnlink/pull/50))
- **legal:** serve the imprint and privacy pages with the govue routes ([#48](https://github.com/ostendorf-cloud/burnlink/pull/48))
- **analytics:** count page views with govue and Umami ([#46](https://github.com/ostendorf-cloud/burnlink/pull/46))
- **webapp:** serve the five secret endpoints ([#44](https://github.com/ostendorf-cloud/burnlink/pull/44))
- **store:** add the Redis-compatible secret store client ([#41](https://github.com/ostendorf-cloud/burnlink/pull/41))
- **web:** add the security page that explains the encryption ([#27](https://github.com/ostendorf-cloud/burnlink/pull/27))
- **requestlink:** receive a secret through a request link ([#20](https://github.com/ostendorf-cloud/burnlink/pull/20))
- **crypto:** port the payload format from old_burnlink ([#12](https://github.com/ostendorf-cloud/burnlink/pull/12))

### Bug Fixes

- **deps:** update module golang.org/x/text to v0.45.0 ([#171](https://github.com/ostendorf-cloud/burnlink/pull/171))
- **deps:** update govue to v0.18.0 ([#158](https://github.com/ostendorf-cloud/burnlink/pull/158))
- **deps:** update govue to v0.16.0 ([#138](https://github.com/ostendorf-cloud/burnlink/pull/138))
- **web:** give the request link page an h1 and a clean heading outline ([#122](https://github.com/ostendorf-cloud/burnlink/pull/122))
- **deps:** update govue to v0.14.0 ([#118](https://github.com/ostendorf-cloud/burnlink/pull/118))
- **ci:** use the client id for the release app token ([#97](https://github.com/ostendorf-cloud/burnlink/pull/97))
- **deps:** update govue to v0.12.0 ([#93](https://github.com/ostendorf-cloud/burnlink/pull/93))
- **deps:** update module github.com/redis/go-redis/v9 to v9.24.1 ([#88](https://github.com/ostendorf-cloud/burnlink/pull/88))
- **requestlink:** address the deferred findings of the #20 review ([#80](https://github.com/ostendorf-cloud/burnlink/pull/80))
- **deps:** update module github.com/redis/go-redis/v9 to v9.24.0 ([#72](https://github.com/ostendorf-cloud/burnlink/pull/72))
- **web:** give the request link page a main landmark and serve /r/<id> ([#29](https://github.com/ostendorf-cloud/burnlink/pull/29))
