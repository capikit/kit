# kit

**This repository is closed.** Each package went to a repository of its own, and nothing new comes in here, corrections included. The versions that exist go on working.

| It was | It is |
|---|---|
| `github.com/capikit/kit/release` | [`github.com/capikit/release`](https://github.com/capikit/release) |
| `github.com/capikit/kit/autoupdate` | [`github.com/capikit/release/autoupdate`](https://github.com/capikit/release) |
| `github.com/capikit/kit/signing` | [`github.com/capikit/release/signing`](https://github.com/capikit/release) |
| `github.com/capikit/kit/cmd/pack` | [`github.com/capikit/release/cmd/pack`](https://github.com/capikit/release) |
| `github.com/capikit/kit/auth` | [`github.com/capikit/auth`](https://github.com/capikit/auth) |
| `github.com/capikit/kit/vault` | [`github.com/capikit/vault`](https://github.com/capikit/vault) |
| `github.com/capikit/kit/netguard` | [`github.com/capikit/netguard`](https://github.com/capikit/netguard) |
| `github.com/capikit/kit/docker` | [`github.com/capikit/containers`](https://github.com/capikit/containers), and the package is named `containers` |
| `github.com/capikit/kit/wallcron` | [`github.com/capikit/wallcron`](https://github.com/capikit/wallcron) |
| `github.com/capikit/kit/cmd/covercheck` | [`github.com/capikit/checks/cmd/covercheck`](https://github.com/capikit/checks) |
| `github.com/capikit/kit/cmd/check-private` | [`github.com/capikit/checks/cmd/check-private`](https://github.com/capikit/checks) |
| `github.com/capikit/kit/cmd/licenses` | [`github.com/capikit/checks/cmd/licenses`](https://github.com/capikit/checks) |

To change a program: correct the imports, then run `go mod tidy`. What `vault` sealed and the passwords that `auth` kept go on working.

The licence is [Apache-2.0](LICENSE).
