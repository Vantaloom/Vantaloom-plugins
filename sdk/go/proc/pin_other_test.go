//go:build !windows && !linux

package proc

func pinToFirstCPU() error { return nil }
