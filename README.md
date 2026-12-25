# plugin-dbus

The `dbus` check verb: observes a D-Bus bus of the place the check runs in. It reports the names on the
bus, or one property of a service. Core compares what it saw with what the check expects.

## What it provides

- `verb:dbus` — takes one of two operations:

| Operation | What the check sees |
|---|---|
| `name` without a `name` | the names on the bus in `stdout`, one per line |
| `name` with a `name` | exit status 0 and the name in `stdout` when a program owns it, 1 when none does |
| `property` | the value of the property in `stdout` |

Both take `bus`: `session`, the default, or `system`. A check that names no `exit_status` expects 0.

## Use it

The verb is built into charly, so a check in a candy or a deployment names only the operation:

```yaml
- check: a program shows desktop notifications
  dbus: {name: {name: org.freedesktop.Notifications}}
  retry: {until: 30s}

- check: no screen saver holds the session
  dbus: {name: {name: org.freedesktop.ScreenSaver}}
  exit_status: 1
  stderr: {contains: no program owns}

- check: the bus lists the panel
  dbus: {name: {}}
  stdout: {contains: org.kde.plasmashell}

- check: the power key does nothing
  dbus:
    property:
      bus: system
      service: org.freedesktop.login1
      path: /org/freedesktop/login1
      interface: org.freedesktop.login1.Manager
      name: HandlePowerKey
  stdout: {equals: "ignore\n"}
```

- A text, a number and a boolean stand in `stdout` as they are, with a line break after them. An array or
  another container stands there as `dbus-send` prints it.
- The check starts no service. For a service that the bus could start, but that does not run, `property` sees the
  same as `name`: exit status 1, and `no program owns …` in `stderr`.
- A bus that cannot be reached and a property that does not exist end with exit status 1 as well, and `stderr`
  says why. So a check that nobody owns a name compares `stderr` too, as above. `retry` waits for the bus.
- The verb calls no other method and sends nothing: to show a notification or to change a setting is not a
  check. Write it as the command of a `run:` step.
- The place the check runs in needs `dbus-send`, or the check ends with exit status 127. Arch, Debian and Ubuntu
  have it in the package `dbus` or one that this installs, Fedora in `dbus-tools`.
- The session bus is the one that `DBUS_SESSION_BUS_ADDRESS` names there, or without it the socket `bus` in
  `$XDG_RUNTIME_DIR`. The check starts no bus.
- `dbus-send` waits at most 25 seconds for a reply of the service, also when the `timeout` of the check is longer.

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-dbus/plugin-dbus/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
