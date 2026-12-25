package dbus

import (
	"os"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/sdk/plugintest"
	"github.com/opencharly/spec/schemacompose"
)

func TestTheSchemaTakesOneOperation(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{"#DbusCheck": {
		`{name: {}}`: true,
		`{name: {bus: "system", name: "org.freedesktop.login1"}}`:                              true,
		`{property: {service: "org.a", path: "/", interface: "org.a.B", name: "C"}}`:           true,
		`{property: {service: "org.a", path: "a", interface: "org.a.B", name: "C"}}`:           false,
		`{property: {service: "org.a", path: "/", interface: "org.a.B"}}`:                      false,
		`{name: {}, property: {service: "org.a", path: "/", interface: "org.a.B", name: "C"}}`: false,
		`{name: {bus: "user"}}`: false,
		`{property: {bus: "user", service: "org.a", path: "/", interface: "org.a.B", name: "C"}}`: false,
		`{name: {}, phase: "ready"}`: false,
		`{method: "list"}`:           false,
		`{notify: {text: "hello"}}`:  false,
		`{dbus: {name: {}}}`:         false,
		`"list"`:                     false,
		`{}`:                         false,
	}})
}

func TestACheckThatNamesNoBusGetsTheSession(t *testing.T) {
	ctx := cuecontext.New()
	module, err := schemacompose.ServedSchema(ctx, os.DirFS("."), "schema")
	if err != nil {
		t.Fatal(err)
	}
	for operation, input := range map[string]string{
		"name":     `{name: {}}`,
		"property": `{property: {service: "org.a", path: "/", interface: "org.a.B", name: "C"}}`,
	} {
		check := module.LookupPath(cue.ParsePath("#DbusCheck")).Unify(ctx.CompileString(input))
		if on, err := check.LookupPath(cue.ParsePath(operation + ".bus")).String(); err != nil || on != "session" {
			t.Errorf("%s: the bus is %q, %v; want session", operation, on, err)
		}
	}
}

func TestTheVerbNeedsExecAlone(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{"#DbusAccess": {
		`["exec"]`:         true,
		`["exec", "copy"]`: false,
		`["forward"]`:      false,
		`[]`:               false,
	}})
}
