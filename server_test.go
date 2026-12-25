package dbus

import (
	"bufio"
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
		if names := strings.Fields(seen.Stdout); failed != "" || seen.ExitStatus != 0 || !slices.Contains(names, bus) || !strings.HasPrefix(seen.Stdout, bus+"\n") {
			t.Errorf("%s: observed %+v, error %q; want a line %s first", on, seen, failed, bus)
		}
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

func propertyOf(service, name string) object {
	return object{"property": object{"bus": "session", "service": service, "path": "/org/freedesktop/DBus", "interface": bus, "name": name}}
}

func TestPropertyObservesAValue(t *testing.T) {
	plugin, started := start(t)
	seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", propertyOf(bus, "Interfaces"), nil)
	if failed != "" || seen.ExitStatus != 0 || !strings.HasPrefix(seen.Stdout, "array [") || !strings.Contains(seen.Stdout, `string "org.freedesktop.DBus.Monitoring"`) {
		t.Errorf("observed %+v, error %q; want the array of interfaces", seen, failed)
	}

	// A quote, a space and a substitution reach the service as they are.
	odd := `it's $(echo "x") y`
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", propertyOf(bus, odd), nil); failed != "" || seen.ExitStatus != 1 || !strings.Contains(seen.Stderr, odd) {
		t.Errorf("observed %+v, error %q; want the error of the service about %s", seen, failed, odd)
	}

	// The bus could start this service. Observing it does not (D-VERB-1).
	seen, failed = plugintest.Check(t.Context(), t, plugin, "dbus", propertyOf("org.charly.Probe", "Any"), nil)
	if failed != "" || seen.ExitStatus != 1 || !strings.HasPrefix(seen.Stderr, "no program owns org.charly.Probe") {
		t.Errorf("observed %+v, error %q; want exit status 1", seen, failed)
	}
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Errorf("the check started the service: %v", err)
	}
}

func TestABusOutOfReachIsAResult(t *testing.T) {
	if _, err := exec.LookPath("dbus-send"); err != nil {
		t.Skip("this host has no dbus-send: ", err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(t.TempDir(), "none"))
	plugin := plugintest.Start(t, "./cmd/serve", plugintest.NewVenue(""))
	for _, input := range []object{{"name": object{"bus": "session"}}, propertyOf(bus, "Features")} {
		if seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", input, nil); failed != "" || seen.ExitStatus == 0 || seen.Stderr == "" {
			t.Errorf("%v: observed %+v, error %q; want the error of dbus-send", input, seen, failed)
		}
	}
}

func TestThePluginAnswersAnErrorWhenNothingRan(t *testing.T) {
	venue := plugintest.NewVenue("venue shell does not serve exec")
	plugin := plugintest.Start(t, "./cmd/serve", venue)
	name := object{"name": object{"bus": "session"}}
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", name, nil); !strings.HasPrefix(failed, "denied: ") {
		t.Errorf("without exec: observed %+v, error %q", seen, failed)
	}
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "other", name, nil); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("a call for another verb was served: %+v, error %q", seen, failed)
	}
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "dbus", object{"list": object{}}, nil); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("another operation was served: %+v, error %q", seen, failed)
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
