# AGENTS.md

For everyone who changes the code of **kit**, people and AI agents.

## What comes in

- Only what at least two of the tools use in the same way. What one of them needs alone stays there.
- It knows no tool by name. The name, the repository, the public key, the folders and the variables of
  the environment are given by the caller.
- It imports nothing of a tool, and has no settings, no database and no screen of its own.
- Something that needs an option for each tool is not the same thing: leave it in the tools.

## Rules

What is the same in every repository of the family is in
[the standard of capikit](https://github.com/capikit/.github/blob/main/STANDARD.md). Here:

- **A change here reaches every tool.** Before 1.0.0 a name can change, and the tools are corrected
  together. Build and test them against the new code before a version of kit goes out.
- **A check of a signature is never made weaker.** `release` refuses the key of another, another
  program, another version, a changed file and a release that is not signed, and
  `TestReleasesAreSigned` has all of these. A program that does not say its key is refused.
- **`autoupdate` runs as root on a folder that the service's user owns.** What it reads there has a
  limit and is a regular file, and what it writes never follows a link.
- **What `vault` sealed opens for ever.** The name of the program, `-dek` and `-secret` are part of it.
  `TestSealedBefore` opens a value of an earlier version: do not make that value again.
- **`auth`, `vault` and `netguard` are for everybody's safety.** Say in the pull request what somebody could
  try against a change there. `netguard` is asked at the moment of the connection, with the address
  that was found, never before.
- **A new library is a cost for all the tools.** Take one only if they have it already.
- Nothing private in the code, the tests or the messages. No target of the Makefile deletes files.

## Commands

| To | Run |
|---|---|
| build | `make build` |
| test | `make test` |
| check the total coverage | `make cover` |
| run all the checks | `make check` |

The tests of `signing` make and open a real key, which takes 1 GB of memory for some seconds.
`KIT_TEST_DOCKER_IMAGE`, an image that is already here, also tries `docker` on the Docker of this computer.

## Try a change in a tool

In a copy of the tool, make a `go.work` that Git ignores. It takes the place of the version in its
`go.mod`:

```
go 1.27.4

use (
	.
	../kit
)
```
