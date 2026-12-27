// Package dbus is the `dbus` check verb: it observes a D-Bus bus of the place the check runs in, the
// names on it or one property of a service. Core compares what it saw with what the check expects
// (D-ROLE-5).
//
// One server serves it in both places a plugin runs: core calls NewServer in its own process for
// the copy its binary carries, and cmd/serve starts the same server as a process of its own
// (D-CORE-4, D-PROTO-3).
package dbus

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/opencharly/plugin-dbus/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/shellquote"
	"github.com/opencharly/spec/spec"
)

//go:embed cue.mod schema
var schema embed.FS

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	return sdk.NewVerbServer("github.com/opencharly/plugin-dbus", schema, "schema", "dbus", observe)
}

func observe(ctx context.Context, check *sdk.VerbCheck, in params.DbusCheck) (spec.CheckOutput, error) {
	for operation, input := range in {
		switch operation {
		case "name":
			return with(input, func(in params.DbusCheckName) (spec.CheckOutput, error) {
				if in.Name == "" {
					return list(ctx, check, in.Bus)
				}
				return owned(ctx, check, in.Bus, in.Name)
			})
		case "property":
			return with(input, func(in params.DbusCheckProperty) (spec.CheckOutput, error) {
				return property(ctx, check, in)
			})
		}
	}
	return spec.CheckOutput{}, callerror.Errorf("invalid", "dbus takes the operation name or property")
}

// with reads the input of an operation as the type generated for it.
func with[T any](input any, run func(T) (spec.CheckOutput, error)) (spec.CheckOutput, error) {
	var in T
	raw, err := json.Marshal(input)
	if err == nil {
		err = json.Unmarshal(raw, &in)
	}
	if err != nil {
		return spec.CheckOutput{}, callerror.Errorf("invalid", "the input of dbus: %s", err)
	}
	return run(in)
}

var stringLine = regexp.MustCompile(`(?m)^ +string "(.*)"$`)

// list puts the names on the bus in stdout, one per line.
func list(ctx context.Context, check *sdk.VerbCheck, bus string) (spec.CheckOutput, error) {
	out, err := call(ctx, check, bus, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus.ListNames")
	var names strings.Builder
	for _, name := range stringLine.FindAllStringSubmatch(out.Stdout, -1) {
		names.WriteString(name[1] + "\n")
	}
	out.Stdout = names.String()
	return out, err
}

// owned says whether a program owns the name: exit status 0 and the name, or 1.
func owned(ctx context.Context, check *sdk.VerbCheck, bus string, name spec.Text) (spec.CheckOutput, error) {
	out, err := owner(ctx, check, bus, name)
	if err == nil && out.ExitStatus == 0 {
		out.Stdout = string(name) + "\n"
	}
	return out, err
}

// owner puts in stdout the unique name of the program that owns the name, or has exit status 1 when none does.
// Asking the bus starts no program (D-VERB-1).
func owner(ctx context.Context, check *sdk.VerbCheck, bus string, name spec.Text) (spec.CheckOutput, error) {
	out, err := call(ctx, check, bus, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus.GetNameOwner", name)
	if err != nil {
		return out, err
	}
	if strings.HasPrefix(out.Stderr, "Error org.freedesktop.DBus.Error.NameHasNoOwner:") {
		out.Stderr = fmt.Sprintf("no program owns %s on the %s bus\n", name, bus)
	}
	if unique := stringLine.FindStringSubmatch(out.Stdout); unique != nil {
		out.Stdout = unique[1]
	}
	return out, nil
}

// property puts the value of one property in stdout. It calls the program that owns the service's name by its
// unique name. The bus starts no program for that one, also when the service has just ended, and would for the
// service's own (D-VERB-1).
func property(ctx context.Context, check *sdk.VerbCheck, in params.DbusCheckProperty) (spec.CheckOutput, error) {
	out, err := owner(ctx, check, in.Bus, in.Service)
	if err != nil || out.ExitStatus != 0 {
		return out, err
	}
	out, err = call(ctx, check, in.Bus, spec.Text(out.Stdout), in.Path, "org.freedesktop.DBus.Properties.Get", in.Interface, in.Name)
	if err == nil && out.ExitStatus == 0 {
		out.Stdout = value(out.Stdout) + "\n"
	}
	return out, err
}

// value is the value in a reply of dbus-send to Properties.Get: `method return …`, then `variant` and the
// value after the word of its type. An array or another container has no such word and stays as it is.
func value(reply string) string {
	_, v, _ := strings.Cut(reply, "\n")
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "variant"))
	kind, scalar, _ := strings.Cut(v, " ")
	switch kind {
	case "string", "signature":
		return strings.TrimSuffix(strings.TrimPrefix(scalar, `"`), `"`)
	case "object":
		return strings.TrimSuffix(strings.TrimPrefix(scalar, `path "`), `"`)
	case "boolean", "byte", "int16", "uint16", "int32", "uint32", "int64", "uint64", "double":
		return scalar
	}
	return v
}

// call asks core to run dbus-send where the check runs (D-VENUE-5). A bus that cannot be reached and an error
// of the service are results. Without a bus, dbus-send of some distros starts one of its own when DISPLAY is
// set, and would then report from that one, so it runs without the variable (D-VERB-1).
func call(ctx context.Context, check *sdk.VerbCheck, bus string, service spec.Text, path spec.AbsPath, method string, args ...spec.Text) (spec.CheckOutput, error) {
	words := []string{"env", "-u", "DISPLAY", "dbus-send", "--" + bus, "--print-reply", "--dest=" + string(service), string(path), method}
	for _, arg := range args {
		words = append(words, "string:"+string(arg))
	}
	for i, word := range words {
		words[i] = shellquote.ShellQuote(word)
	}
	stdout, stderr, exit, err := check.Run(ctx, strings.Join(words, " "))
	return spec.CheckOutput{ExitStatus: exit, Stdout: stdout, Stderr: stderr}, err
}
