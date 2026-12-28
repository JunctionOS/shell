package interp

import (
	"math/bits"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func raiseExecSignal(sig syscall.Signal) {
	if sig == syscall.SIGKILL {
		// SIGKILL has no disposition to reset.
		_ = unix.Kill(os.Getpid(), sig)
		return
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// Use the kernel default in place of Go's signal handler.
	var dfl, old [4]uint64 // Linux sigaction fits in 32 bytes on every Go arch.
	maskSize := uintptr(8)
	switch runtime.GOARCH {
	case "mips", "mipsle", "mips64", "mips64le":
		maskSize = 16
	}
	if _, _, err := syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(sig),
		uintptr(unsafe.Pointer(&dfl)), uintptr(unsafe.Pointer(&old)), maskSize, 0, 0); err != 0 {
		return
	}
	defer func() {
		_, _, _ = syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(sig),
			uintptr(unsafe.Pointer(&old)), 0, maskSize, 0, 0)
	}()

	var mask, oldMask unix.Sigset_t
	mask.Val[(sig-1)/bits.UintSize] = 1 << ((sig - 1) % bits.UintSize)
	if err := unix.PthreadSigmask(unix.SIG_UNBLOCK, &mask, &oldMask); err != nil {
		return
	}
	defer unix.PthreadSigmask(unix.SIG_SETMASK, &oldMask, nil)

	// Deliver on syscall return so gosh cannot exit first.
	_ = unix.Tgkill(os.Getpid(), unix.Gettid(), sig)
}
