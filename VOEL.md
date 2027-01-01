# Syncthing as modified for Voel 1.2

**This branch is for an older version of Voel.** The current version of Voel
uses the branch `voel/v2.2.0`. If you use Voel 1.2, please update to the latest
version from the App Store.

This branch contains the modified version of Syncthing that was built into
[Voel](https://getvoel.app) 1.2, a notes app for iPhone and iPad. It is published
so that the source code of the modified files is available, as the Mozilla
Public License 2.0 requires.

**This is not an official Syncthing release.** Voel is not affiliated with, or
endorsed by, the Syncthing project. For Syncthing itself, go to
<https://syncthing.net> or <https://github.com/syncthing/syncthing>.

## Base version

- Upstream repository: <https://github.com/syncthing/syncthing>
- Tag: `v2.1.3`
- Commit: `946e2b83a1f6c6ae119427c09e0a5802940b82ff`

To see every change: `git diff v2.1.3..voel/v2.1.3-app1.2`

## Voel version

| Voel (iOS) | Syncthing | Source |
|---|---|---|
| 1.2 | v2.1.3, modified | branch `voel/v2.1.3-app1.2` |

For other versions of Voel, see `VOEL.md` on the branch `voel/v2.2.0`.

## Changes

Four source files differ from `v2.1.3`. Comments next to the changes contain
the words `VOEL patch`.

| Change | Files | Reason |
|---|---|---|
| Add a `disableOutbound` device option, off by default. Such a device is never looked up or dialed, but may connect to us. | `lib/config/deviceconfiguration.go`, `lib/connections/service.go` | Lets a user add a device that only makes incoming connections. |
| Drop relay addresses when relays are off. | `lib/connections/service.go` | No connection goes through a relay when the user has turned relays off. |
| If a discovery server URL has an `id=` parameter, check the server's ID during the TLS handshake. Never follow redirects from a discovery server. | `lib/discover/global.go` | A server with the wrong ID gets no request and no client certificate. |
| Turn STUN off when the STUN server list is empty, and no longer when NAT port mapping is off. | `lib/config/optionsconfiguration.go` | Makes the two settings independent. |

Tests for these changes are in the files named `voel_*_test.go`.

Voel's own source code is not part of this repository.

## License

Syncthing and the changes to it are licensed under the Mozilla Public License
2.0. See [LICENSE](LICENSE) and [AUTHORS](AUTHORS).

## Contact

For questions about these changes, open an issue in this repository. Please do
not report problems with Voel's modified version to the Syncthing project.
