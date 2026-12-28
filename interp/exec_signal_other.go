//go:build !linux

package interp

import (
	"os"
	"os/signal"
	"syscall"
)

func raiseExecSignal(sig syscall.Signal) {
	signal.Reset(sig)
	_ = syscall.Kill(os.Getpid(), sig)
}
