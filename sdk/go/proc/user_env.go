package proc

import (
	"os"
	"strings"
)

// UserEnviron is the environment for programs that belong to the user or to an agent: terminals, commands, agents. It is
// that of this process without what the kernel tells its plugins (VTL_*). With those, a Vantaloom started in a terminal or
// by an agent would work on the data of the running one. Add what such a program needs by name.
func UserEnviron() []string {
	env := os.Environ()
	out := make([]string, 0, len(env))
	for _, item := range env {
		if !strings.HasPrefix(strings.ToUpper(item), "VTL_") {
			out = append(out, item)
		}
	}
	return out
}
