//go:build windows

package engine

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// detectDriver checks Windows Registry directly without spawning reg.exe,
// eliminating console window flashes and subprocess overhead.
func detectDriver(name string) bool {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+name, registry.QUERY_VALUE); err == nil {
		_ = k.Close()
		return true
	}

	if strings.EqualFold(name, "ViGEmBus") {
		for _, path := range []string{
			`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`,
			`SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
		} {
			if hasUninstallEntryMatching(path, "vigem") {
				return true
			}
		}
	}
	return false
}

func hasUninstallEntryMatching(rootPath, needle string) bool {
	root, err := registry.OpenKey(registry.LOCAL_MACHINE, rootPath, registry.READ)
	if err != nil {
		return false
	}
	defer root.Close()

	names, err := root.ReadSubKeyNames(-1)
	if err != nil {
		return false
	}
	for _, sub := range names {
		if strings.Contains(strings.ToLower(sub), needle) {
			return true
		}
		k, err := registry.OpenKey(root, sub, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		disp, _, derr := k.GetStringValue("DisplayName")
		_ = k.Close()
		if derr == nil && strings.Contains(strings.ToLower(disp), needle) {
			return true
		}
	}
	return false
}
