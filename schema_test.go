package dbus

import (
	"testing"

	"github.com/opencharly/sdk/plugintest"
)

func TestTheSchemaTakesOneOperation(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{"#DbusCheck": {
		`{name: {}}`: true,
		`{name: {bus: "system", name: "org.freedesktop.login1"}}`:                              true,
		`{property: {service: "org.a", path: "/", interface: "org.a.B", name: "C"}}`:           true,
		`{property: {service: "org.a", path: "a", interface: "org.a.B", name: "C"}}`:           false,
		`{property: {service: "org.a", path: "/", interface: "org.a.B"}}`:                      false,
		`{name: {}, property: {service: "org.a", path: "/", interface: "org.a.B", name: "C"}}`: false,
		`{name: {bus: "user"}}`:      false,
		`{name: {}, phase: "ready"}`: false,
		`{method: "list"}`:           false,
		`{notify: {text: "hello"}}`:  false,
		`{dbus: {name: {}}}`:         false,
		`"list"`:                     false,
		`{}`:                         false,
	}})
}

func TestTheVerbNeedsExecAlone(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{"#DbusAccess": {
		`["exec"]`:         true,
		`["exec", "copy"]`: false,
		`["forward"]`:      false,
		`[]`:               false,
	}})
}
