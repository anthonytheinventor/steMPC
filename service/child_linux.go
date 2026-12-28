package main

import "syscall"

// childOf makes a child process end with this one, where the system can.
func childOf() *syscall.SysProcAttr { return &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} }
