package proc

// RaiseOwnPriority moves the calling process to the highest scheduling priority it may take without special
// privileges, for a process that has to keep running when the machine is loaded (the resource watchdog, L51):
//   - Windows: HIGH_PRIORITY_CLASS (REALTIME needs the increase-base-priority privilege and can starve the system);
//   - Linux: the lowest nice value RLIMIT_NICE allows (CAP_SYS_NICE: -20), on every thread of the process;
//   - macOS / BSD: nice -20 when permitted, otherwise the current value stays.
//
// It returns the priority the process has afterwards (as the platform names it) and, when it could not be raised,
// why — the process keeps running at the priority it reports.
func RaiseOwnPriority() (actual string, err error) {
	return raiseOwnPriority()
}
