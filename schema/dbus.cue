// The `dbus` verb: observe a D-Bus bus of the place the check runs in. The fields beside it, such as
// run_as and stdout, are spec's, not the verb's (D-VERB-3).
//
// params/cue_types_gen.go is generated from this file; params/params_test.go holds the two together.

package schema

import "github.com/opencharly/spec/schema"

// #DbusCheck — what a check writes under `dbus`: the operation `name` or `property`.
#DbusCheck: schema.#DbusCheck
