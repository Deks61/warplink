//go:build windows

package engine

import (
	"os/exec"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	jobMu     sync.Mutex
	jobHandle windows.Handle
)

func ensureProcessJobLocked() (windows.Handle, error) {
	if jobHandle != 0 {
		return jobHandle, nil
	}
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(
		h,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	jobHandle = h
	return h, nil
}

// AssignPIDToJob attaches a child process PID to WarpLink's shared Job Object
// configured with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE so no orphan sunshine.exe
// or Moonlight.exe survives a crash or forced kill of WarpLink.
func AssignPIDToJob(pid int) error {
	if pid <= 0 {
		return nil
	}
	jobMu.Lock()
	job, err := ensureProcessJobLocked()
	jobMu.Unlock()
	if err != nil {
		return err
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(proc)
	return windows.AssignProcessToJobObject(job, proc)
}

// CloseProcessJob closes the shared Job Object handle, causing the Windows kernel
// to immediately terminate any still-running child processes assigned to it.
func CloseProcessJob() {
	jobMu.Lock()
	h := jobHandle
	jobHandle = 0
	jobMu.Unlock()
	if h != 0 {
		_ = windows.CloseHandle(h)
	}
}

// KillOrphanWarpLinkApollo terminates any leftover sunshine.exe processes whose
// command line references WarpLink's isolated host config directory (hostDir or its parent).
func KillOrphanWarpLinkApollo(hostDir string) {
	if strings.TrimSpace(hostDir) == "" {
		return
	}
	marker := strings.ReplaceAll(strings.ToLower(hostDir), `'`, `''`)
	ps := `Get-CimInstance Win32_Process -Filter "Name='sunshine.exe'" -ErrorAction SilentlyContinue | ` +
		`Where-Object { $_.CommandLine -and $_.CommandLine.ToLower().Contains('` + marker + `') } | ` +
		`ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", ps)
	hideConsole(cmd)
	_ = cmd.Run()
}
