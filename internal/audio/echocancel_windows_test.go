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
}
