package engine

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// moveNew gives a file or folder another name or place on the same drive. It never replaces anything.
func moveNew(from, to string) error {
	a, err := windows.UTF16PtrFromString(rawPath(from))
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(rawPath(to))
	if err != nil {
		return err
	}
	switch err = windows.MoveFileEx(a, b, 0); err {
	case windows.ERROR_NOT_SAME_DEVICE:
		return errOtherDrive
	case windows.ERROR_ALREADY_EXISTS, windows.ERROR_FILE_EXISTS:
		return errTaken
	}
	return err
}

var (
	procCopyFile = kernel32.NewProc("CopyFileExW")
	copying      sync.Map // number of a copy -> func(done int64) bool
	copyNumber   atomic.Uintptr
	copyStep     = sync.OnceValue(func() uintptr {
		return syscall.NewCallback(func(total, done, streamSize, streamDone uintptr, stream, reason uint32, src, dst, data uintptr) uintptr {
			if f, ok := copying.Load(data); ok && !f.(func(int64) bool)(int64(done)) {
				return 1 // stop and take away what was written
			}
			return 0
		})
	})
)

// copyNew copies a file with its times, attributes and hidden streams, and never onto something that is there already.
func copyNew(ctx context.Context, from, to string, step func(done int64)) error {
	a, err := windows.UTF16PtrFromString(rawPath(from))
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(rawPath(to))
	if err != nil {
		return err
	}
	n := copyNumber.Add(1)
	copying.Store(n, func(done int64) bool { step(done); return ctx.Err() == nil })
	defer copying.Delete(n)
	const failIfExists = 1
	r, _, err := procCopyFile.Call(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), copyStep(), n, 0, failIfExists)
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
	switch {
	case r != 0:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case err == windows.ERROR_FILE_EXISTS || err == windows.ERROR_ALREADY_EXISTS:
		return errTaken
	}
	return err
}

// heldBy: another program holds the file, that is why it could not be moved.
func heldBy(err error) bool {
	return err == windows.ERROR_SHARING_VIOLATION || err == windows.ERROR_LOCK_VIOLATION
}
