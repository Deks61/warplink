//go:build windows

package doctor

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32           = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

func hideCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}

func findZapretRoots() []string {
	var roots []string
	seen := make(map[string]bool)
	for _, drive := range []string{`D:\`, `C:\`, `E:\`} {
		matches, _ := filepath.Glob(filepath.Join(drive, "zapret*"))
		for _, m := range matches {
			low := strings.ToLower(m)
			if !seen[low] {
				seen[low] = true
				roots = append(roots, m)
			}
		}
	}
	return roots
}

func checkFirewall(env Environment) CheckItem {
	cmd := exec.Command("netsh", "advfirewall", "firewall", "show", "rule", "name=WarpLink Signaling TCP 8080")
	hideCmd(cmd)
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err == nil && (strings.Contains(text, "8080") || strings.Contains(text, "WarpLink")) {
		return CheckItem{
			ID:     "firewall",
			Title:  "Брандмауэр Windows (TCP 8080 / UDP 51820)",
			Status: StatusOK,
			Detail: "Правила входящего трафика для WarpLink активны.",
		}
	}
	return CheckItem{
		ID:         "firewall",
		Title:      "Брандмауэр Windows (TCP 8080 / UDP 51820)",
		Status:     StatusWarn,
		Detail:     "Правило WarpLink не найдено — друзья могут не достучаться до твоего Radmin-узла.",
		CanAutoFix: true,
		NeedsAdmin: true,
		FixLabel:   "Добавить правила (UAC)",
	}
}

func fixFirewall(env Environment) error {
	exe := strings.ReplaceAll(env.ExecutablePath, `"`, "")
	script := `netsh advfirewall firewall delete rule name="WarpLink Signaling TCP 8080" >nul 2>&1 & ` +
		`netsh advfirewall firewall add rule name="WarpLink Signaling TCP 8080" dir=in action=allow protocol=TCP localport=8080 & ` +
		`netsh advfirewall firewall delete rule name="WarpLink Tunnel UDP 51820" >nul 2>&1 & ` +
		`netsh advfirewall firewall add rule name="WarpLink Tunnel UDP 51820" dir=in action=allow protocol=UDP localport=51820`
	if exe != "" {
		script += ` & netsh advfirewall firewall delete rule name="WarpLink App" >nul 2>&1 & ` +
			`netsh advfirewall firewall add rule name="WarpLink App" dir=in action=allow program="` + exe + `" enable=yes`
	}

	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString("cmd.exe")
	params, _ := windows.UTF16PtrFromString("/c " + script)
	ret, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(params)),
		0,
		0, // SW_HIDE
	)
	if ret <= 32 {
		return fmt.Errorf("запрос прав администратора (UAC) отклонён (код %d)", ret)
	}
	return nil
}
