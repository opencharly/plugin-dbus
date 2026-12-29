package dbus

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/opencharly/sdk/plugintest"
	pb "github.com/opencharly/spec/proto"
)

const bus = "org.freedesktop.DBus"

type object = map[string]any

// start starts the plugin as core does, in a venue with a bus of its own that is both its session and its
// system bus. The bus can start the service org.charly.Probe, which writes the file started.
func start(t *testing.T) (plugin pb.CharlyClient, started string) {
	t.Helper()
	if _, err := exec.LookPath("dbus-daemon"); err != nil {
		t.Skip("this host has no dbus-daemon: ", err)
	}
	dir := t.TempDir()
	started = filepath.Join(dir, "started")
	services := filepath.Join(dir, "dbus-1", "services")
	if err := os.MkdirAll(services, 0o700); err != nil {
		t.Fatal(err)
	}
	service := "[D-BUS Service]\nName=org.charly.Probe\nExec=/bin/sh -c \"touch " + started + "\"\n"
	if err := os.WriteFile(filepath.Join(services, "org.charly.Probe.service"), []byte(service), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_DIRS", dir)
	daemon := exec.CommandContext(t.Context(), "dbus-daemon", "--session", "--nofork", "--print-address")
	out, err := daemon.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = daemon.Wait() }) // the context of the test has ended it
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("the bus printed no address: %v", err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
	t.Setenv("DBUS_SYSTEM_BUS_ADDRESS", strings.TrimSpace(address))
	return plugintest.Start(t, "./cmd/serve", plugintest.NewVenue("")), started
}

func TestNameObservesTheNamesOnTheBus(t *testing.T) {
	plugin, _ := start(t)
	for _, on := range []string{"session", "system"} {
		seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", object{"name": object{"bus": on}}, nil)
		if failed != "" || seen.ExitStatus != 0 || !slices.Contains(strings.Split(seen.Stdout, "\n"), bus) {
			t.Errorf("%s: observed %+v, error %q; want a line %s", on, seen, failed, bus)
		}
	}
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", object{"name": object{}}, nil); failed != "" || !strings.Contains(seen.Stdout, bus+"\n") {
		t.Errorf("without a bus: observed %+v, error %q; want the names of the session", seen, failed)
	}
	seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", object{"name": object{"bus": "session", "name": bus}}, nil)
	if failed != "" || seen.ExitStatus != 0 || seen.Stdout != bus+"\n" {
		t.Errorf("observed %+v, error %q; want exit status 0 and the name", seen, failed)
	}
	for _, name := range []string{"org.none", "org.charly.Probe"} {
		seen, failed = plugintest.Check(t.Context(), t, plugin, "dbus", object{"name": object{"bus": "session", "name": name}}, nil)
		if want := "no program owns " + name + " on the session bus\n"; failed != "" || seen.ExitStatus != 1 || seen.Stderr != want {
			t.Errorf("observed %+v, error %q; want exit status 1 and %q", seen, failed, want)
		}
	}
}

func propertyOf(on, service, path, name string) object {
	return object{"property": object{"bus": on, "service": service, "path": path, "interface": bus, "name": name}}
}

func TestPropertyObservesAValue(t *testing.T) {
	plugin, started := start(t)
	seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", propertyOf("session", bus, "/org/freedesktop/DBus", "Interfaces"), nil)
	if failed != "" || seen.ExitStatus != 0 || !strings.HasPrefix(seen.Stdout, "array [") || !strings.HasSuffix(seen.Stdout, "]\n") || !strings.Contains(seen.Stdout, `string "org.freedesktop.DBus.Monitoring"`) {
		t.Errorf("observed %+v, error %q; want the array of interfaces", seen, failed)
	}

	// A quote, a space and a substitution reach the service as they are. A path takes no substitution (#AbsPath): the check ends before
	// a program runs.
	odd := `it's $(echo "x") y`
	seen, failed = plugintest.Check(t.Context(), t, plugin, "dbus", propertyOf("session", bus, "/org/freedesktop/DBus", odd), nil)
	if failed != "" || seen.ExitStatus != 1 || seen.Stdout != "" || !strings.Contains(seen.Stderr, odd) {
		t.Errorf("observed %+v, error %q; want an error about %s and no value", seen, failed, odd)
	}
	seen, failed = plugintest.Check(t.Context(), t, plugin, "dbus", propertyOf("session", bus, "/"+odd, "Features"), nil)
	if !strings.HasPrefix(failed, "invalid: ") || !strings.Contains(failed, "#DbusCheck: property.path") || seen.Stderr != "" {
		t.Errorf("observed %+v, error %q; want that the path is refused", seen, failed)
	}

	// The bus could start this service. Observing it does not (D-VERB-1).
	seen, failed = plugintest.Check(t.Context(), t, plugin, "dbus", propertyOf("session", "org.charly.Probe", "/", "Any"), nil)
	if failed != "" || seen.ExitStatus != 1 || !strings.HasPrefix(seen.Stderr, "no program owns org.charly.Probe") {
		t.Errorf("observed %+v, error %q; want exit status 1", seen, failed)
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Errorf("the check started the service: %v", err)
	}
}

// TestAServiceThatEndsDuringTheCheckStaysOff: the service ends after the first call of the check, and the bus
// could start it for the second.
func TestAServiceThatEndsDuringTheCheckStaysOff(t *testing.T) {
	plugin, started := start(t)
	tool, err := exec.LookPath("dbus-test-tool")
	if err != nil {
		t.Skip("this host has no dbus-test-tool to be a service: ", err)
	}
	send, err := exec.LookPath("dbus-send")
	if err != nil {
		t.Fatal(err)
	}
	service := exec.Command(tool, "black-hole", "--name=org.charly.Probe")
	if err := service.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		_ = service.Wait() // the check ends it, below
	}()
	runs := send + " --session --print-reply --dest=" + bus + " /org/freedesktop/DBus " + bus + ".NameHasOwner string:org.charly.Probe | grep -q "
	if out, err := exec.Command("timeout", "20", "sh", "-c", "until "+runs+"true; do :; done").CombinedOutput(); err != nil {
		t.Fatalf("the service does not run: %v: %s", err, out)
	}
	// The first dbus-send of the check leaves a bus without the service.
	dir := t.TempDir()
	script := "#!/bin/sh\n" + send + ` "$@"; status=$?` + fmt.Sprintf("\nkill %d 2>/dev/null\nuntil %sfalse; do :; done\nexit $status\n", service.Process.Pid, runs)
	if err := os.WriteFile(filepath.Join(dir, "dbus-send"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(filepath.ListSeparator)+os.Getenv("PATH"))
	seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", propertyOf("session", "org.charly.Probe", "/", "Any"), nil)
	if failed != "" || seen.ExitStatus != 1 || seen.Stdout != "" || !strings.Contains(seen.Stderr, "ServiceUnknown") {
		t.Errorf("observed %+v, error %q; want exit status 1 and that the program is gone", seen, failed)
	}
	<-ended
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Errorf("the check started the service: %v", err)
	}
}

// TestABusOutOfReachIsAResult: of the two buses only the system bus answers. Each observation says so of the one
// it was asked for, and never that nobody owns the name.
func TestABusOutOfReachIsAResult(t *testing.T) {
	plugin, _ := start(t)
	none := filepath.Join(t.TempDir(), "none")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+none)
	for name, input := range map[string]func(on string) object{
		"the names":  func(on string) object { return object{"name": object{"bus": on}} },
		"one name":   func(on string) object { return object{"name": object{"bus": on, "name": bus}} },
		"a property": func(on string) object { return propertyOf(on, bus, "/org/freedesktop/DBus", "Features") },
	} {
		seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", input("session"), nil)
		if failed != "" || seen.ExitStatus != 1 || seen.Stdout != "" || !strings.Contains(seen.Stderr, none) {
			t.Errorf("%s: observed %+v, error %q; want exit status 1 and the error of dbus-send about %s", name, seen, failed, none)
		}
		if seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", input("system"), nil); failed != "" || seen.ExitStatus != 0 {
			t.Errorf("%s of the system bus: observed %+v, error %q; want exit status 0", name, seen, failed)
		}
	}
}

func TestThePluginAnswersAnErrorWhenNothingRan(t *testing.T) {
	venue := plugintest.NewVenue("venue shell does not serve exec")
	plugin := plugintest.Start(t, "./cmd/serve", venue)
	name := object{"name": object{"bus": "session"}}
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", name, nil); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("without exec: observed %+v, error %q", seen, failed)
	}
	// With DISPLAY, dbus-send of Debian and Ubuntu starts a session bus where there is none (D-VERB-1).
	if asked := venue.Asked(); len(asked) != 1 || !strings.HasPrefix(string(asked[0].Command[2]), "'env' '-u' 'DISPLAY' 'dbus-send' ") {
		t.Errorf("core was asked for %+v, want dbus-send without DISPLAY", asked)
	}
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "other", name, nil); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("a call for another verb was served: %+v, error %q", seen, failed)
	}
	for what, input := range map[string]object{"another operation": {"list": object{}}, "a number as the name": {"name": object{"bus": "session", "name": 5}}} {
		if seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", input, nil); !strings.HasPrefix(failed, "invalid: ") {
			t.Errorf("%s was served: %+v, error %q", what, seen, failed)
		}
	}
}

// TestValue holds what the tools of dbus 1.16 print: dbus-send for properties of logind and systemd, and
// dbus-monitor for the types that neither has, sent with busctl.
func TestValue(t *testing.T) {
	const reply = "method return time=1.2 sender=:1.4 -> destination=:1.9 serial=3 reply_serial=2\n   variant       "
	for printed, want := range map[string]string{
		"uint64 2\n":                  "2",
		"double 1\n":                  "1",
		"boolean false\n":             "false",
		"byte 5\n":                    "5",
		"int16 -3\n":                  "-3",
		"uint16 3\n":                  "3",
		"int32 -3\n":                  "-3",
		"uint32 0\n":                  "0",
		"int64 -3\n":                  "-3",
		"signature \"as\"\n":          "as",
		"string \"ignore\"\n":         "ignore",
		"string \"\"\n":               "",
		"string \" a \"b\" \n c \"\n": " a \"b\" \n c ",
		"object path \"/org/a\"\n":    "/org/a",
		"array [\n      ]\n":          "array [\n      ]",
		"struct {\n         uint32 0\n         object path \"/\"\n      }\n": "struct {\n         uint32 0\n         object path \"/\"\n      }",
	} {
		if got := value(reply + printed); got != want {
			t.Errorf("%q: got %q, want %q", printed, got, want)
		}
	}
}
