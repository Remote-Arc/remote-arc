package lifeline

import (
	"io"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Argument is for the other systems (grip_unix.go).
const Argument = "--end-with-agent"

// Watch is for the other systems.
func Watch(io.Reader) int { return 0 }

// grip is a job object for each process. Windows closes this Agent's handles when
// it ends, however that is, and with the last handle of a job all that runs in it.
type grip struct{ jobs map[Process]windows.Handle }

func newGrip(string, *sync.Mutex) grip { return grip{jobs: map[Process]windows.Handle{}} }

func limit(job windows.Handle, flags uint32) error {
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = flags
	_, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	return err
}

func (g *grip) hold(p Process) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	// A program that asks to leave the job may, as one that is meant to stay does.
	if limit(job, windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE|windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK) != nil || join(job, uint32(p.PID)) != nil {
		windows.CloseHandle(job)
		return
	}
	// What it starts from here on is in the job with it. What it started before,
	// as cmd.exe does at once, is not.
	for _, pid := range startedBy(uint32(p.PID)) {
		_ = join(job, pid)
	}
	g.jobs[p] = job
}

func join(job windows.Handle, pid uint32) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	return windows.AssignProcessToJobObject(job, process)
}

// startedBy names the processes that pid started, and those that they did. A
// process keeps the number of the one that started it, also when that has ended and
// another has the number: none is older than what it was started by.
func startedBy(pid uint32) (all []uint32) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snapshot)
	parents := map[uint32][]uint32{}
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		parents[entry.ParentProcessID] = append(parents[entry.ParentProcessID], entry.ProcessID)
	}
	seen := map[uint32]bool{pid: true}
	for next := []uint32{pid}; len(next) > 0; next = next[1:] {
		for _, child := range parents[next[0]] {
			if !seen[child] && createdAt(child) >= createdAt(next[0]) {
				seen[child] = true
				all, next = append(all, child), append(next, child)
			}
		}
	}
	return all
}

// letGo closes the job without ending what is in it: a server that a coding agent
// left running goes on, as it does without a job.
func (g *grip) letGo(p Process) {
	if job, ok := g.jobs[p]; ok {
		_ = limit(job, windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK)
		windows.CloseHandle(job)
		delete(g.jobs, p)
	}
}

func (g *grip) release() {
	for p := range g.jobs {
		g.letGo(p)
	}
}

func endTree(pid int) {
	kill := exec.Command("taskkill.exe", "/PID", strconv.Itoa(pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = kill.Run()
}
