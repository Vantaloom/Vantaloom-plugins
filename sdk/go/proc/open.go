package proc

import (
	"runtime"
	"strings"
)

// Open hands a web address or a local path to the program the user's system opens it with. That program outlives this
// process, so a browser it had to start does not close with the plugin that asked for it.
func Open(target string) error {
	_, err := StartDetached(openSpec(runtime.GOOS, target))
	return err
}

func openSpec(system, target string) Spec {
	// Both Windows programs pass on the window state they were started with: a hidden one would open a browser nobody sees.
	spec := Spec{Args: []string{target}, Env: UserEnviron(), ShowWindow: true}
	switch {
	case system == "darwin":
		spec.Path = "open"
	case system != "windows":
		spec.Path = "xdg-open"
	case strings.HasPrefix(target, "http://"), strings.HasPrefix(target, "https://"):
		spec.Path, spec.Args = "rundll32.exe", []string{"url.dll,FileProtocolHandler", target}
	default:
		spec.Path = "explorer.exe"
	}
	return spec
}
