# kit

Go code that the tools of capikit share. It is for those who write them, not for those who use them.

| Package | What it does |
|---|---|
| `release` | Finds the releases of a program on GitHub, checks who signed them, downloads, tries and installs them, and puts the last one back |
| `autoupdate` | How a program that runs as a service updates itself: the request, the health after the restart, the result, and the schedule |
| `auth` | Keeps passwords, and makes the tokens of sessions and API keys |
| `vault` | Seals the secrets of a tool in its database, with a key for each workspace under one master key |
| `netguard` | The way out to addresses that people choose, closed to the server itself and its private network |
| `docker` | A small client of the Docker Engine API |
| `wallcron` | Schedules by the clock on the wall, also on a machine that goes to sleep |
| `signing` | The command that makes the key of the releases and signs with it |

| Command | What it does |
|---|---|
| `cmd/pack` | Compresses the files that a binary carries |
| `cmd/licenses` | Writes the licences of all that a binary contains |
| `cmd/covercheck` | Checks how much of a change the tests run |
| `cmd/check-private` | Looks for personal and server data in what a change adds |

The commands need no installation. In a repository that has kit in its `go.mod`:

```bash
go run github.com/capikit/kit/cmd/check-private origin/main HEAD
```

## Use the releases

The program says who it is, once:

```go
//go:embed release.pub
var key string

var Program = release.Program{Name: "shop", Repository: "ana/shop", Key: key}
```

Then it installs a version in the place of the file that runs:

```go
c := release.Client{Program: Program}
latest, err := c.Latest(ctx)
// ...
err = c.Install(ctx, latest.Version, "/usr/local/bin/shop")
```

`Install` refuses what the key did not sign for that program and that version. To show or ask something between its steps, call `Check`, `Fetch`, `Try` and `Replace`.

A release of another repository, which `Client.Repository` names, is taken without a signature when `Client.Key` is empty.

[AGENTS.md](AGENTS.md) says what comes in and how it is changed. The licence is [Apache-2.0](LICENSE).
