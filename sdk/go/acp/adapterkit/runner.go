package adapterkit

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1/acp_hostv1connect"
	"vantaloom.dev/sdk/go/plugin"
	"vantaloom.dev/sdk/go/transport"
)

// RunAdapterPlugin boots an `AcpAdapterService` child plugin process with 1 line in `main.go`,
// automatically binding `spec.PluginDataDir` to the kernel-provisioned plugin sandbox directory.
func RunAdapterPlugin(spec Spec) {
	plugin.Run(spec.PluginID, func(env plugin.RuntimeEnv, _ *plugin.Scope, mux *http.ServeMux) error {
		if strings.TrimSpace(spec.PluginDataDir) == "" && strings.TrimSpace(env.DataDir) != "" {
			spec.PluginDataDir = env.DataDir
			_ = os.MkdirAll(filepath.Join(env.DataDir, "bin"), 0o755)
		}
		if spec.OnStart != nil {
			spec.OnStart(env)
		}
		path, handler := acp_hostv1connect.NewAcpAdapterServiceHandler(NewHandler(spec), transport.DefaultHandlerOptions()...)
		mux.Handle(path, handler)
		return nil
	})
}

// EnsureV1URL normalizes an M12 gateway base URL to end with `/v1`.
func EnsureV1URL(gw string) string {
	gw = strings.TrimRight(strings.TrimSpace(gw), "/")
	if gw == "" {
		return ""
	}
	if !strings.HasSuffix(gw, "/v1") {
		return gw + "/v1"
	}
	return gw
}

// FirstNonEmpty returns the first non-whitespace string in `vals`.
func FirstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// WritePrivateFile atomically writes sensitive runtime configuration or credential material
// inside a 0700 parent directory with strict 0600 file permissions (never 0644 in shared temp!).
func WritePrivateFile(dst string, data []byte) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".vtl-priv-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	_ = os.Chmod(tmpName, 0o600)

	attempts := 1
	if runtime.GOOS == "windows" {
		attempts = 5
	}
	var renameErr error
	for i := range attempts {
		renameErr = os.Rename(tmpName, dst)
		if renameErr == nil {
			break
		}
		if i+1 < attempts {
			time.Sleep(time.Duration(i+1) * 5 * time.Millisecond)
		}
	}
	if renameErr != nil {
		_ = os.Remove(tmpName)
		return renameErr
	}
	return os.Chmod(dst, 0o600)
}
