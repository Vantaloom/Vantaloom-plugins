package adapterkit

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// L42: where package managers put a globally installed CLI, so an agent installed with npm / pnpm / bun / Volta / nvm /
// fnm / Scoop / WinGet / Homebrew is found even when Vantaloom was started without the shell's PATH (a GUI launch).

// Binary origins reported in AgentRuntimeDescriptor.binary_origin.
const (
	OriginManaged  = "managed"
	OriginCustom   = "custom"
	OriginAlias    = "alias"
	OriginPath     = "path"
	OriginVendor   = "vendor"
	OriginNpm      = "npm"
	OriginPnpm     = "pnpm"
	OriginBun      = "bun"
	OriginVolta    = "volta"
	OriginNvm      = "nvm"
	OriginFnm      = "fnm"
	OriginScoop    = "scoop"
	OriginWinget   = "winget"
	OriginHomebrew = "homebrew"
)

// BinDir is a folder that may hold an agent's program and how it got there.
type BinDir struct {
	Path   string
	Origin string
}

// ToolEnv is what the package-manager lookup reads (a struct so tests can fake every OS on one machine).
type ToolEnv struct {
	GOOS     string
	Home     string
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
	Glob     func(string) ([]string, error)
}

func currentToolEnv() ToolEnv {
	home, _ := os.UserHomeDir()
	return ToolEnv{GOOS: runtime.GOOS, Home: home, Getenv: os.Getenv, ReadFile: os.ReadFile, Glob: filepath.Glob}
}

// PackageManagerBinDirs lists the global bin folders of the common package managers, in a fixed order.
func PackageManagerBinDirs(env ToolEnv) []BinDir {
	get := func(k string) string {
		if env.Getenv == nil {
			return ""
		}
		return strings.TrimSpace(env.Getenv(k))
	}
	win := env.GOOS == "windows"
	home := strings.TrimSpace(env.Home)
	join := func(parts ...string) string {
		if win {
			return strings.Join(parts, `\`)
		}
		return filepath.Join(parts...)
	}
	var out []BinDir
	add := func(path, origin string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		if slices.ContainsFunc(out, func(d BinDir) bool { return d.Path == path }) {
			return
		}
		out = append(out, BinDir{Path: path, Origin: origin})
	}
	npmBin := func(prefix string) string {
		if prefix == "" {
			return ""
		}
		if win {
			return prefix
		}
		return join(prefix, "bin")
	}

	// npm: an explicit prefix (environment, then ~/.npmrc), else the platform default.
	prefix := FirstNonEmpty(get("NPM_CONFIG_PREFIX"), get("npm_config_prefix"))
	if prefix == "" && home != "" && env.ReadFile != nil {
		if raw, err := env.ReadFile(join(home, ".npmrc")); err == nil {
			prefix = npmrcPrefix(string(raw), home, get)
		}
	}
	add(npmBin(prefix), OriginNpm)
	if win {
		if appData := get("APPDATA"); appData != "" {
			add(join(appData, "npm"), OriginNpm)
		}
	} else if home != "" {
		add(join(home, ".npm-global", "bin"), OriginNpm)
	}

	// pnpm
	if p := get("PNPM_HOME"); p != "" {
		add(p, OriginPnpm)
	} else {
		switch env.GOOS {
		case "windows":
			if l := get("LOCALAPPDATA"); l != "" {
				add(join(l, "pnpm"), OriginPnpm)
			}
		case "darwin":
			if home != "" {
				add(join(home, "Library", "pnpm"), OriginPnpm)
			}
		default:
			if home != "" {
				add(join(home, ".local", "share", "pnpm"), OriginPnpm)
			}
		}
	}

	// bun
	if b := get("BUN_INSTALL"); b != "" {
		add(join(b, "bin"), OriginBun)
	} else if home != "" {
		add(join(home, ".bun", "bin"), OriginBun)
	}

	// Volta
	if v := get("VOLTA_HOME"); v != "" {
		add(join(v, "bin"), OriginVolta)
	} else if win {
		if l := get("LOCALAPPDATA"); l != "" {
			add(join(l, "Volta", "bin"), OriginVolta)
		}
	} else if home != "" {
		add(join(home, ".volta", "bin"), OriginVolta)
	}

	// nvm: the active node's bin, else the newest installed version; nvm-windows keeps globals in its symlink folder.
	if win {
		add(get("NVM_SYMLINK"), OriginNvm)
	} else {
		if b := get("NVM_BIN"); b != "" {
			add(b, OriginNvm)
		} else if home != "" && env.Glob != nil {
			nvmDir := FirstNonEmpty(get("NVM_DIR"), join(home, ".nvm"))
			if hits, err := env.Glob(join(nvmDir, "versions", "node", "*", "bin")); err == nil && len(hits) > 0 {
				slices.SortFunc(hits, func(a, b string) int {
					return CompareVersions(filepath.Base(filepath.Dir(b)), filepath.Base(filepath.Dir(a)))
				})
				add(hits[0], OriginNvm)
			}
		}
		// fnm's default alias
		if home != "" {
			fnmDir := FirstNonEmpty(get("FNM_DIR"), join(home, ".local", "share", "fnm"))
			add(join(fnmDir, "aliases", "default", "bin"), OriginFnm)
		}
	}

	if win {
		// Scoop (user and global) and WinGet's links.
		scoop := get("SCOOP")
		if scoop == "" && home != "" {
			scoop = join(home, "scoop")
		}
		if scoop != "" {
			add(join(scoop, "shims"), OriginScoop)
		}
		scoopGlobal := get("SCOOP_GLOBAL")
		if scoopGlobal == "" {
			if pd := get("ProgramData"); pd != "" {
				scoopGlobal = join(pd, "scoop")
			}
		}
		if scoopGlobal != "" {
			add(join(scoopGlobal, "shims"), OriginScoop)
		}
		if l := get("LOCALAPPDATA"); l != "" {
			add(join(l, "Microsoft", "WinGet", "Links"), OriginWinget)
		}
	} else {
		// Homebrew: Apple Silicon, Intel macOS, Linuxbrew.
		add("/opt/homebrew/bin", OriginHomebrew)
		add("/usr/local/bin", OriginHomebrew)
		if env.GOOS == "linux" {
			add("/home/linuxbrew/.linuxbrew/bin", OriginHomebrew)
			if home != "" {
				add(join(home, ".linuxbrew", "bin"), OriginHomebrew)
			}
			add("/snap/bin", OriginPath)
		}
	}
	return out
}

// npmrcPrefix reads `prefix=` from an .npmrc (`~` and `${VAR}` expanded); "" when absent.
func npmrcPrefix(text, home string, getenv func(string) string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != "prefix" {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if strings.HasPrefix(v, "~") {
			v = home + v[1:]
		}
		v = os.Expand(v, func(name string) string { return getenv(name) })
		return strings.TrimSpace(v)
	}
	return ""
}
