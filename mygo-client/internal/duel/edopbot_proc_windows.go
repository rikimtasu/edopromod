//go:build windows

package duel

import (
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	winCreateNoWindow             = 0x08000000
	winJobObjectExtendedLimitInfo = 9
	winJobObjectKillOnJobClose    = 0x00002000
	winProcessSetQuota            = 0x0100
	winProcessTerminate           = 0x0001
)

var (
	pCreateJobObjectW        = kernel32DLL.NewProc("CreateJobObjectW")
	pSetInformationJobObject = kernel32DLL.NewProc("SetInformationJobObject")
	pAssignProcessToJobObj   = kernel32DLL.NewProc("AssignProcessToJobObject")
	pOpenProcess             = kernel32DLL.NewProc("OpenProcess")
)

type jobObjectBasicLimitInfo struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	_pad0                   uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	_pad1                   uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobObjectExtendedLimitInfo struct {
	BasicLimitInformation jobObjectBasicLimitInfo
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

type sidecarJob struct {
	handle syscall.Handle
}

func configureHiddenCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow,
	}
}

func attachProcessToKillJob(pid int) *sidecarJob {
	if pid <= 0 {
		return nil
	}
	jobH, _, _ := pCreateJobObjectW.Call(0, 0)
	if jobH == 0 {
		return nil
	}
	var info jobObjectExtendedLimitInfo
	info.BasicLimitInformation.LimitFlags = winJobObjectKillOnJobClose
	ok, _, _ := pSetInformationJobObject.Call(
		jobH,
		winJobObjectExtendedLimitInfo,
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
	)
	if ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(jobH))
		return nil
	}
	procH, _, _ := pOpenProcess.Call(winProcessSetQuota|winProcessTerminate, 0, uintptr(pid))
	if procH == 0 {
		_ = syscall.CloseHandle(syscall.Handle(jobH))
		return nil
	}
	defer syscall.CloseHandle(syscall.Handle(procH))
	assigned, _, _ := pAssignProcessToJobObj.Call(jobH, procH)
	if assigned == 0 {
		_ = syscall.CloseHandle(syscall.Handle(jobH))
		return nil
	}
	return &sidecarJob{handle: syscall.Handle(jobH)}
}

func (j *sidecarJob) Close() {
	if j == nil || j.handle == 0 {
		return
	}
	_ = syscall.CloseHandle(j.handle)
	j.handle = 0
}
