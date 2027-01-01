# Syncthing as modified for Voel

This branch contains the modified version of Syncthing that is built into
[Voel](https://getvoel.app), a notes app for iPhone and iPad. It is published
so that the source code of the modified files is available, as the Mozilla
Public License 2.0 requires.

**This is not an official Syncthing release.** Voel is not affiliated with, or
endorsed by, the Syncthing project. For Syncthing itself, go to
<https://syncthing.net> or <https://github.com/syncthing/syncthing>.

## Base version

- Upstream repository: <https://github.com/syncthing/syncthing>
- Tag: `v2.2.0`
- Commit: `4c7658921531133bfcb7f73679bf4263555d5332`

To see every change: `git diff v2.2.0..voel/v2.2.0-app1.6`

## Voel version

| Voel (iOS) | Syncthing | Source |
|---|---|---|
| 1.6 | v2.2.0, modified | branch `voel/v2.2.0-app1.6` |

For other versions of Voel, see `VOEL.md` on the branch `voel/v2.2.0`.
Versions 1.4 and 1.5 use that branch. It has every change below except the
last one, so `git diff voel/v2.2.0..voel/v2.2.0-app1.6` shows what version 1.6
added.

## Changes

Nine source files differ from `v2.2.0`. Comments next to the changes contain
the words `VOEL patch`.

| Change | Files | Reason |
|---|---|---|
| Add a `disableOutbound` device option, off by default. Such a device is never looked up or dialed, but may connect to us. | `lib/config/deviceconfiguration.go`, `lib/connections/service.go` | Lets a user add a device that only makes incoming connections. |
| Drop relay addresses that the configuration does not allow. With relays off, none are dialed. With only specific relays configured, only those are dialed. With a public relay pool, nothing changes. | `lib/connections/service.go` | Lets a user use only their own relay. |
| If a discovery server URL has an `id=` parameter, check the server's ID during the TLS handshake. Never follow redirects from a discovery server. | `lib/discover/global.go` | A server with the wrong ID gets no request and no client certificate. |
| Do not hold the discovery manager's lock while waiting for a discovery server. | `lib/discover/manager.go` | A server that does not answer no longer delays configuration changes. |
| Turn STUN off when the STUN server list is empty, and no longer when NAT port mapping is off. | `lib/config/optionsconfiguration.go` | Makes the two settings independent. |
| If a relay URL has an `id=` parameter, check the relay's ID during the TLS handshake. | `lib/relay/client/methods.go`, `lib/relay/client/static.go` | A relay with the wrong ID gets no relay message and no client certificate. |
| Remove the `X-Syncthing-ID` header, and use fixed names instead of the short device ID in cookie names and the basic auth realm. | `lib/api/api.go` | Clients that have not authenticated do not need the device ID. |
| Close a connection that is added to the model after the model has stopped, instead of registering it. | `lib/model/model.go` | Voel stops Syncthing and starts it again when a setting changes. A connection that arrived during the stop stayed open and unused, and the other device kept it as its primary connection, so nothing was synchronized for up to a few minutes. |

Tests for these changes are in the files named `voel_*_test.go`. The change to
`lib/api/api.go` has no test here.

## Differences that affect other uses

- The web GUI does not work with the change to `lib/api/api.go`. Voel does not
  include the web GUI; it builds Syncthing as a library with the `noassets`
  build tag.
- The integration test `test/http_test.go` expects the `X-Syncthing-ID` header.

Voel's own source code is not part of this repository.

## License

Syncthing and the changes to it are licensed under the Mozilla Public License
2.0. See [LICENSE](LICENSE) and [AUTHORS](AUTHORS).

## Contact

For questions about these changes, open an issue in this repository. Please do
not report problems with Voel's modified version to the Syncthing project.
