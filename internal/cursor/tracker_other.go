//go:build !windows

package cursor

type TrackedWindow struct {
	PID        int
	HWND       uintptr
	DisplayIdx uint8
	StreamW    int
	StreamH    int
}

type Tracker struct{}

func NewTracker(_ func(Packet)) *Tracker        { return &Tracker{} }
func (t *Tracker) Start()                       {}
func (t *Tracker) SetWindows(_ []TrackedWindow) {}
func (t *Tracker) SetEnabled(_ bool)            {}
func (t *Tracker) SetInteractive(_ bool)        {}
func (t *Tracker) Close()                       {}
