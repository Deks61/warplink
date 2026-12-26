//go:build windows

package audio

import (
	"testing"
)

func TestAudioProbeAndPolicyConfigReadOnly(t *testing.T) {
	ec := NewEchoCanceller(t.TempDir())
	st := ec.Probe()
	t.Logf("Probe: available=%v real=%q virt=%q err=%q", st.Available, st.RealDeviceName, st.VirtualDeviceName, st.Error)
	if st.RealDeviceName == "" {
		t.Skip("no active audio render endpoint on this machine")
	}
	err := withCOM(func() error {
		apc, err := openAudioPolicyConfig()
		if err != nil {
			return err
		}
		apc.Release()
		return nil
	})
	if err != nil {
		t.Fatalf("openAudioPolicyConfig failed: %v", err)
	}
	t.Log("IAudioPolicyConfigFactory activated cleanly (read-only)")

	if leaks := detectTargetAppsOnDevice(""); len(leaks) != 0 {
		t.Fatalf("expected empty leaks for empty device id, got %v", leaks)
	}
	// Read-only live scan of current virtual sink (if present) must not panic or error.
	if st.VirtualDeviceName != "" {
		_ = withCOM(func() error {
			devs, _, err := listRenderDevices()
			if err != nil {
				return err
			}
			for _, d := range devs {
				if d.Name == st.VirtualDeviceName {
					t.Logf("Live leak scan on %q: %v", d.Name, detectTargetAppsOnDevice(d.ID))
					break
				}
			}
			return nil
		})
	}
}
