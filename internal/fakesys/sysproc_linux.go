package fakesys

import "syscall"

// sysProcAttr ends the simulator with the process that started it, even when that one is
// killed or a test binary panics and never reaches Close: no node process is left behind.
func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
