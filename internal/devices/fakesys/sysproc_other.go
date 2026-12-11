//go:build !linux

package fakesys

import "syscall"

// sysProcAttr: elsewhere Close is what ends the simulator.
func sysProcAttr() *syscall.SysProcAttr { return nil }
