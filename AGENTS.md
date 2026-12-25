# plugin-dbus — agent rules

> The org rulebook is the umbrella [`AGENTS.md`](https://github.com/opencharly/opencharly/blob/main/AGENTS.md)
> (opencharly/opencharly). It governs this repo. This file adds the rules only this repo has; read
> the org rulebook first. The D-numbers are rows of the umbrella's
> [`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md).

## C0 for this repo

- `/charly-internals:plugin` — before any change to the verb or its manifest.
- `/charly-internals:go` — before any change to Go code or to `schema/dbus.cue`.
- `/charly-check:check` — before a check is written or run.

## A check starts no service

*Enforces: C3 (D-VERB-1).* **When:** you add a call to a service on the bus. **Do:** ask the bus first
whether a program owns the name (`owned` in `plugin.go`), because a call to a name that nobody owns makes the bus start
the service that is registered for it. **Done when:** the new call has a case like the one of `org.charly.Probe`
in `TestPropertyObservesAValue`, a service that the bus could start, and the case shows that it stays off.

## The bus is reached through core

*Enforces: C3 (D-VENUE-5).* **When:** you change how the plugin talks to a bus. **Do:** ask core for `exec`:
the bus is a local socket of the place the check runs in, and the plugin is not in that place. Use only
`dbus-send`; `gdbus` and `busctl` are missing on some distros that have a bus. Run it without `DISPLAY`, or it
starts a bus of its own on some of them.
**Done when:** `go test ./...` passes on a host with `dbus-daemon`, and skips no test there.

## The gate

Before a push, run the commands of every class the change has, in this repository's root.

| Change class | Command |
|---|---|
| `schema/dbus.cue` | `go test ./params -update` first: it generates `params/cue_types_gen.go` again |
| Go code or the schema | `go vet ./...`, `golangci-lint run ./...`, `go test -race ./...` |
| A `charly.yml` | `charly box validate` |

## Where things are documented

- `README.md` — what the verb does and how a check uses it.
- `schema/dbus.cue` — the input the verb takes.
