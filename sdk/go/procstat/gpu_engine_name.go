package procstat

import (
	"strconv"
	"strings"
)

// parseGPUEngineInstance reads a Windows `GPU Engine` counter instance name,
// "pid_1234_luid_0x00000000_0x0000D1F4_phys_0_eng_3_engtype_VideoDecode": the process and the engine it ran on
// (adapter luid + physical adapter + engine index; the engine type is only a label of that engine).
func parseGPUEngineInstance(name string) (pid int, engine string, ok bool) {
	rest, found := strings.CutPrefix(name, "pid_")
	if !found {
		return 0, "", false
	}
	num, rest, found := strings.Cut(rest, "_")
	if !found {
		return 0, "", false
	}
	pid, err := strconv.Atoi(num)
	if err != nil || pid <= 0 {
		return 0, "", false
	}
	if !strings.HasPrefix(rest, "luid_") {
		return 0, "", false
	}
	if i := strings.Index(rest, "_engtype_"); i >= 0 {
		rest = rest[:i]
	}
	if !strings.Contains(rest, "_eng_") {
		return 0, "", false
	}
	return pid, rest, true
}
