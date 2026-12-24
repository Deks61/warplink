//go:build !windows

package audio

type EchoCanceller struct {
	stateDir string
}

func NewEchoCanceller(stateDir string) *EchoCanceller {
	return &EchoCanceller{stateDir: stateDir}
}

func RestoreIfNeeded(_ string) error {
	return nil
}

func (e *EchoCanceller) Probe() EchoCancelStatus {
	return EchoCancelStatus{Available: false, Error: "supported on Windows only"}
}

func (e *EchoCanceller) Status(enabled bool) EchoCancelStatus {
	return EchoCancelStatus{Enabled: enabled, Available: false}
}

func (e *EchoCanceller) Start() error {
	return nil
}

func (e *EchoCanceller) Stop() {}
