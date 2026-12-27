package execution

import (
	"errors"
	"net"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// listenForAgent: the socket is a file in the user's own folder, whose rights say
// who may connect. Windows has these since 10 1803; before that, no watcher starts.
func listenForAgent(socket string) (net.Listener, error) { return net.Listen("unix", socket) }

func nobodyListens(e error) bool { return errors.Is(e, windows.WSAECONNREFUSED) }

// apart starts a watcher without a window, and outside the job of whatever started
// this Agent; where that job does not allow it, in the job.
func apart(cmd *exec.Cmd) []*exec.Cmd {
	flags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP)
	inside := exec.Command(cmd.Path, cmd.Args[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags | windows.CREATE_BREAKAWAY_FROM_JOB}
	inside.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
	return []*exec.Cmd{cmd, inside}
}

// holdTree puts this watcher, and so all that it starts, in a job that ends with it,
// however it ends. letGo is for a command that ended by itself: what it left running
// goes on, as it does without a watcher. A program that asks to leave the job may.
func holdTree() (letGo func(), err error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limit := func(flags uint32) error {
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
		info.BasicLimitInformation.LimitFlags = flags
		_, e := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
		return e
	}
	if err = limit(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK); err == nil {
		err = windows.AssignProcessToJobObject(job, windows.CurrentProcess())
	}
	if err != nil {
		windows.CloseHandle(job)
		return nil, err
	}
	return func() { _ = limit(windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK) }, nil
}

// endLeft: the job has ended them with the watcher.
func endLeft(int) {}

var procWideCharToMultiByte = kernel32.NewProc("WideCharToMultiByte")

// encodeOutput is text as a console program prints it, the reverse of decodeOutput.
func encodeOutput(text string) []byte {
	cp := oemCodePage()
	wide, e := windows.UTF16FromString(text)
	if e != nil || cp == 0 || cp == codePageUTF8 || len(wide) < 2 {
		return nil
	}
	wide = wide[:len(wide)-1]
	n, _, _ := procWideCharToMultiByte.Call(uintptr(cp), 0, uintptr(unsafe.Pointer(&wide[0])), uintptr(len(wide)), 0, 0, 0, 0)
	if n == 0 {
		return nil
	}
	b := make([]byte, n)
	n, _, _ = procWideCharToMultiByte.Call(uintptr(cp), 0, uintptr(unsafe.Pointer(&wide[0])), uintptr(len(wide)), uintptr(unsafe.Pointer(&b[0])), n, 0, 0)
	return b[:n]
}
