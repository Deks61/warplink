package audio

// EchoCancelStatus reports the current state of WarpLink's built-in
// Parsec-style Discord echo cancellation (virtual sink loopback bridge
// + per-app Windows audio endpoint pinning).
type EchoCancelStatus struct {
	Enabled           bool     `json:"enabled"`
	Active            bool     `json:"active"`
	Available         bool     `json:"available"`
	RealDeviceName    string   `json:"real_device_name,omitempty"`
	VirtualDeviceName string   `json:"virtual_device_name,omitempty"`
	PinnedApps        []string `json:"pinned_apps,omitempty"`
	LeakApps          []string `json:"leak_apps,omitempty"`
	Error             string   `json:"error,omitempty"`
}
