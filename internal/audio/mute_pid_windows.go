//go:build windows

package audio

import (
	"context"
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
)

// MuteProcessAudio mutes the Windows WASAPI audio session belonging to pid on the default
// render endpoint (used to silence secondary Moonlight.exe windows so audio never doubles).
func MuteProcessAudio(ctx context.Context, pid uint32) error {
	if pid == 0 {
		return fmt.Errorf("invalid pid 0")
	}
	deadline := time.Now().Add(6 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		if err := ctx.Err(); err != nil {
			return err
		}
		found, err := tryMutePIDOnce(pid)
		if err == nil && found {
			return nil
		}
		if err != nil {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	if lastErr != nil {
		return lastErr
	}
	return fmt.Errorf("audio session for pid %d not found within timeout", pid)
}

func tryMutePIDOnce(targetPID uint32) (bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	coErr := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED)
	if coErr == nil {
		defer ole.CoUninitialize()
	}

	var mmde *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &mmde); err != nil {
		return false, err
	}
	defer mmde.Release()

	var dev *wca.IMMDevice
	if err := mmde.GetDefaultAudioEndpoint(wca.ERender, wca.EConsole, &dev); err != nil {
		return false, err
	}
	defer dev.Release()

	var asm *wca.IAudioSessionManager2
	if err := dev.Activate(wca.IID_IAudioSessionManager2, wca.CLSCTX_ALL, nil, &asm); err != nil {
		return false, err
	}
	defer asm.Release()

	var sessEnum *wca.IAudioSessionEnumerator
	if err := asm.GetSessionEnumerator(&sessEnum); err != nil {
		return false, err
	}
	defer sessEnum.Release()

	var count int
	if err := sessEnum.GetCount(&count); err != nil {
		return false, err
	}

	for i := 0; i < count; i++ {
		var ctrl *wca.IAudioSessionControl
		if err := sessEnum.GetSession(i, &ctrl); err != nil || ctrl == nil {
			continue
		}
		var ctrl2 *wca.IAudioSessionControl2
		if disp, err := ctrl.QueryInterface(wca.IID_IAudioSessionControl2); err != nil || disp == nil {
			ctrl.Release()
			continue
		} else {
			ctrl2 = (*wca.IAudioSessionControl2)(unsafe.Pointer(disp))
		}
		var spid uint32
		_ = ctrl2.GetProcessId(&spid)
		if spid == targetPID {
			disp, qerr := ctrl.QueryInterface(wca.IID_ISimpleAudioVolume)
			if qerr == nil && disp != nil {
				vol := (*wca.ISimpleAudioVolume)(unsafe.Pointer(disp))
				serr := vol.SetMute(true, (*ole.GUID)(unsafe.Pointer(nil)))
				vol.Release()
				ctrl2.Release()
				ctrl.Release()
				if serr != nil {
					return false, serr
				}
				return true, nil
			}
		}
		ctrl2.Release()
		ctrl.Release()
	}
	return false, nil
}
