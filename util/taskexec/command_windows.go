package taskexec

import (
	"golang.org/x/sys/windows"
	"os/exec"
	"time"
	"unsafe"
)

var workerJob windows.Handle

func configure(cmd *exec.Cmd) {
	cmd.WaitDelay = 50 * time.Second
	cmd.Cancel = func() error { return Kill(cmd) }
}

// Assigning the worker makes all subsequently created tools members of the job.
// The handle intentionally stays open until process exit, killing any orphans.
func ProtectWorker() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, windows.CurrentProcess())
	}
	if err != nil {
		windows.CloseHandle(job)
		return err
	}
	workerJob = job
	return nil
}
