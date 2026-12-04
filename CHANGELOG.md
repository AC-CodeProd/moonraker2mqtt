# Changelog

## [0.5.0](https://github.com/AC-CodeProd/moonraker2mqtt/compare/v0.4.2...v0.5.0) (2026-12-04)


### Features

* **esp32s3:** add experimental ESP32-S3 firmware ([aa5c852](https://github.com/AC-CodeProd/moonraker2mqtt/commit/aa5c8521ddb9dd313099bf8f958affa6e7af3e08))
* **esp32s3:** support a personalized setup password ([eae801e](https://github.com/AC-CodeProd/moonraker2mqtt/commit/eae801e04bb16e4c096ce3e2e40043388c03f66b))
* isolate host platform and add ESP32-S3 firmware target ([672b4f5](https://github.com/AC-CodeProd/moonraker2mqtt/commit/672b4f5d2ced583f297af587e076326dd9af4d18))


### Bug Fixes

* **bridge:** check cleanup and monitoring errors ([2100e6a](https://github.com/AC-CodeProd/moonraker2mqtt/commit/2100e6a258dce6f47dc2b262e9a9fc0a91471c76))
* **bridge:** lowercase moonraker recovery error ([32a3453](https://github.com/AC-CodeProd/moonraker2mqtt/commit/32a34535dd0b609d25c9585a69bc0aa924b0fb76))
* **ci:** correct release formatting check ([3e94758](https://github.com/AC-CodeProd/moonraker2mqtt/commit/3e94758658e249ed81bc6a43a3b4eee998634ce5))
* **docker:** exclude private files from build contexts ([cd63229](https://github.com/AC-CodeProd/moonraker2mqtt/commit/cd63229b6276ba2649f8f09677cf53237a31891c))
* **esp32s3:** reduce memory fragmentation and reset disconnected sessions ([8a3828a](https://github.com/AC-CodeProd/moonraker2mqtt/commit/8a3828a5ef811604ba657864fe45dc6848e07216))
* **esp32s3:** send setup portal replies to the client ([30036cb](https://github.com/AC-CodeProd/moonraker2mqtt/commit/30036cb27ba2b44da80eae608efeeefe5216e712))
* **esp32s3:** use legacy JSON implementation ([b297f90](https://github.com/AC-CodeProd/moonraker2mqtt/commit/b297f9089cb6b7bbdf8e9d705be113d6cc4817fb))
* **logger:** retain serial output errors ([09be07f](https://github.com/AC-CodeProd/moonraker2mqtt/commit/09be07feb5d739c37c7999890585aff6c1cd6ed2))
* **mqtt:** bound suback frames before native decoding ([e87de7b](https://github.com/AC-CodeProd/moonraker2mqtt/commit/e87de7b23f09f7f13f2e8ad44ac36b420361e84e))
* **mqtt:** bound writes after link loss and retry cleanup safely ([22cb4f1](https://github.com/AC-CodeProd/moonraker2mqtt/commit/22cb4f100b98d3b81215d8c7c3dcb58fdb396be2))
* **mqtt:** handle fragmented native packet reads ([fd90a9e](https://github.com/AC-CodeProd/moonraker2mqtt/commit/fd90a9e77d04f631d8341e96398176622919a27a))
* **mqtt:** preserve disconnect write errors before timeout ([0eb52b2](https://github.com/AC-CodeProd/moonraker2mqtt/commit/0eb52b22a0ae8c91e88d0fb89967b92d0cd01289))
* **mqtt:** preserve shutdown order and cancel startup dials ([f0b5ccc](https://github.com/AC-CodeProd/moonraker2mqtt/commit/f0b5ccc1b4a21332892475e9add5d4bf7fdaeebe))
* **mqtt:** preserve startup cleanup errors ([7516a88](https://github.com/AC-CodeProd/moonraker2mqtt/commit/7516a884c598760caa0ebbcff714e0c4b7e93c0e))
* **mqtt:** preserve transport cleanup errors ([9c820c8](https://github.com/AC-CodeProd/moonraker2mqtt/commit/9c820c8da163cddb1a5f048ae5e748eb4520eb47))
* **mqtt:** propagate transport deadline errors ([96ba299](https://github.com/AC-CodeProd/moonraker2mqtt/commit/96ba299a80b4ce1305c981a8a54f2016ac6e13e8))
* **mqtt:** serialize native client state ownership ([4dd2f14](https://github.com/AC-CodeProd/moonraker2mqtt/commit/4dd2f1458515772cebb6ae1fd96d83f9a1d1bc70))
* **nativetcp:** drain output before normal close ([ed8e653](https://github.com/AC-CodeProd/moonraker2mqtt/commit/ed8e653e8e63dd197c1e7f132d40dc1e3054782a))
* **nativetcp:** reject dial admission after parent cancellation ([d4ef9ac](https://github.com/AC-CodeProd/moonraker2mqtt/commit/d4ef9ac0d84e99caaa8ca36fec9eb2192c310a14))
* **release:** parse the annotated version file ([dc1dba1](https://github.com/AC-CodeProd/moonraker2mqtt/commit/dc1dba19f8663639b75e8401c6c5fe8540c6b5ec))
* **release:** parse the annotated version file ([d3c05b0](https://github.com/AC-CodeProd/moonraker2mqtt/commit/d3c05b0f0f6a4a90708fba8b9241326363bae919))
* **release:** resume interrupted asset uploads ([622d049](https://github.com/AC-CodeProd/moonraker2mqtt/commit/622d049cee9b1e7ea1d5dff5420b27b5e9b44a69))
* **setup:** propagate portal response and cleanup errors ([cb8e2e9](https://github.com/AC-CodeProd/moonraker2mqtt/commit/cb8e2e93d9480d13d92ff99a3433872335fe27e6))
* **setup:** validate boot config before staging settings ([ec0270c](https://github.com/AC-CodeProd/moonraker2mqtt/commit/ec0270c0861bfbe4efe482d39ddb61ff371b0a93))
* **websocket:** check client handshake request writes ([3e55321](https://github.com/AC-CodeProd/moonraker2mqtt/commit/3e55321f87df81fafc98ee7997bd6353e62f4b2b))
* **websocket:** check server handshake response writes ([2e5334b](https://github.com/AC-CodeProd/moonraker2mqtt/commit/2e5334bfaf46dbcf03cbc3bdbacf212b6b5f65db))
* **websocket:** handle frame header and payload write errors ([f3b796d](https://github.com/AC-CodeProd/moonraker2mqtt/commit/f3b796d17e9217c5cda37b18dbfadd97e43264d3))
* **websocket:** preserve handshake rejection write errors ([ed3c79f](https://github.com/AC-CodeProd/moonraker2mqtt/commit/ed3c79f81e9218fdc15f66bef0aceee4fa6cb985))
* **websocket:** propagate control frame handling errors ([be00ce5](https://github.com/AC-CodeProd/moonraker2mqtt/commit/be00ce5ae59f5e42e6f27666f43393ac96532d7f))
* **websocket:** propagate frame write and drain errors ([f2e5414](https://github.com/AC-CodeProd/moonraker2mqtt/commit/f2e5414114892cf8a21fd509d6bb651eb87448be))
* **websocket:** surface server connection close errors ([e6d7cc3](https://github.com/AC-CodeProd/moonraker2mqtt/commit/e6d7cc3a4d607c1cab25e9cf6385cbe891b2bda7))

## [0.4.2](https://github.com/AC-CodeProd/moonraker2mqtt/compare/v0.4.1...v0.4.2) (2025-10-26)


### Miscellaneous Chores

* release 0.4.2 ([ea0b2ba](https://github.com/AC-CodeProd/moonraker2mqtt/commit/ea0b2ba7cde7cd3285592d7f426cf9f5aae4eb30))

## [0.4.1](https://github.com/AC-CodeProd/moonraker2mqtt/compare/v0.4.0...v0.4.1) (2025-10-26)


### Miscellaneous Chores

* release 0.4.1 ([b12ae2a](https://github.com/AC-CodeProd/moonraker2mqtt/commit/b12ae2aa75d30a0ff5b0dd87525e80aa6abf33cf))

## [0.4.0](https://github.com/AC-CodeProd/moonraker2mqtt/compare/v0.3.1...v0.4.0) (2025-10-25)


### Features

* add version information logging on application startup ([fe65c31](https://github.com/AC-CodeProd/moonraker2mqtt/commit/fe65c31f232a8678791686e8d6c630c910292364))

## [0.3.1](https://github.com/AC-CodeProd/moonraker2mqtt/compare/v0.3.0...v0.3.1) (2025-10-25)


### Bug Fixes

* **docker:** improve logging setup and file permissions ([d8d567c](https://github.com/AC-CodeProd/moonraker2mqtt/commit/d8d567c528e2f5e725cd76b580a8651ed0de5dc5))

## [0.3.0](https://github.com/AC-CodeProd/moonraker2mqtt/compare/v0.2.0...v0.3.0) (2025-10-25)


### Features

* enhance connection robustness and observability ([cc20269](https://github.com/AC-CodeProd/moonraker2mqtt/commit/cc202696f20fea99914c087e852f526a27a22797))

## [0.2.0](https://github.com/AC-CodeProd/moonraker2mqtt/compare/v0.1.0...v0.2.0) (2025-10-25)


### Features

* improve graceful shutdown handling and logging ([352f63b](https://github.com/AC-CodeProd/moonraker2mqtt/commit/352f63bbca046eaed3c1d754bd89d384b9c7fb87))

## [0.1.0](https://github.com/AC-CodeProd/moonraker2mqtt/compare/v0.0.1...v0.1.0) (2025-10-23)


### Features

* add Docker support with multi-stage builds ([2b930dc](https://github.com/AC-CodeProd/moonraker2mqtt/commit/2b930dcdc988220487dc7eb0953f3d45a92dd1b4))
