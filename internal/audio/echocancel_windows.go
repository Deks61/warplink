//go:build windows

package audio

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
	"golang.org/x/sys/windows"
)

const (
	restoreFileName       = "audio_restore.json"
	devInterfaceRender    = "#{e6327cad-dcec-4949-ae8a-991e976a79d2}"
	mmDevAPIPrefix        = `\\?\SWD#MMDEVAPI#`
	policyConfigClassName = "Windows.Media.Internal.AudioPolicyConfig"
	waveFormatIEEEFloat   = 3
)

var (
	clsidPolicyConfigClient = ole.NewGUID("{870af99c-171d-4f9e-af0d-e63df40c2bc9}")
	iidIPolicyConfig        = ole.NewGUID("{f8679f50-850a-41cf-9c72-430f290290c8}")
	iidAudioPolicy21H2      = ole.NewGUID("{ab3d4648-e242-459f-b02f-541c70306324}")
	iidAudioPolicy1809      = ole.NewGUID("{2a59116d-6c4f-45e0-a74f-707e3fef9258}")

	modCombase                  = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize            = modCombase.NewProc("RoInitialize")
	procRoGetActivationFactory  = modCombase.NewProc("RoGetActivationFactory")
	procWindowsCreateString     = modCombase.NewProc("WindowsCreateString")
	procWindowsDeleteString     = modCombase.NewProc("WindowsDeleteString")
	procCoCreateInstance        = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	procCoUninitialize          = windows.NewLazySystemDLL("ole32.dll").NewProc("CoUninitialize")
	procCoInitializeEx          = windows.NewLazySystemDLL("ole32.dll").NewProc("CoInitializeEx")

	targetExcludedApps = map[string]string{
		"discord.exe":       "Discord",
		"discordptb.exe":    "Discord PTB",
		"discordcanary.exe": "Discord Canary",
		"vesktop.exe":       "Vesktop",
		"telegram.exe":      "Telegram",
	}
)

type restoreState struct {
	RealDeviceID   string   `json:"real_device_id"`
	RealDeviceName string   `json:"real_device_name"`
	PinnedPIDs     []uint32 `json:"pinned_pids,omitempty"`
}

type renderDevice struct {
	ID   string
	Name string
}

// EchoCanceller routes games/system audio through a virtual render sink
// (Steam Streaming Speakers or VB-Audio Cable Input), mirrors it back to the
// host's real speakers via a low-latency WASAPI loopback bridge, and pins voice
// chat apps (Discord / Telegram) directly to the real speakers via WinRT
// IAudioPolicyConfigFactory so remote guests never hear Discord echo.
type EchoCanceller struct {
	stateDir string

	mu         sync.Mutex
	active     bool
	realDev    renderDevice
	virtDev    renderDevice
	pinnedPIDs map[uint32]string
	leakApps   []string
	lastErr    string
	cancel     context.CancelFunc
	wg         sync.WaitGroup
}

func NewEchoCanceller(stateDir string) *EchoCanceller {
	return &EchoCanceller{
		stateDir:   stateDir,
		pinnedPIDs: make(map[uint32]string),
	}
}

func (e *EchoCanceller) restorePath() string {
	return filepath.Join(e.stateDir, restoreFileName)
}

// RestoreIfNeeded recovers the host's real default audio device after an
// unclean shutdown or crash while EchoCanceller was active.
func RestoreIfNeeded(stateDir string) error {
	path := filepath.Join(stateDir, restoreFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var st restoreState
	if err := json.Unmarshal(data, &st); err != nil {
		_ = os.Remove(path)
		return nil
	}
	if st.RealDeviceID != "" {
		_ = withCOM(func() error {
			_ = setDefaultEndpointRoles(st.RealDeviceID, wca.EConsole, wca.EMultimedia)
			if len(st.PinnedPIDs) > 0 {
				if apc, err := openAudioPolicyConfig(); err == nil {
					defer apc.Release()
					for _, pid := range st.PinnedPIDs {
						_ = apc.SetPersistedDefaultAudioEndpoint(pid, wca.ERender, wca.EConsole, "")
						_ = apc.SetPersistedDefaultAudioEndpoint(pid, wca.ERender, wca.EMultimedia, "")
						_ = apc.SetPersistedDefaultAudioEndpoint(pid, wca.ERender, wca.ECommunications, "")
					}
				}
			}
			return nil
		})
	}
	_ = os.Remove(path)
	return nil
}

// Probe inspects available audio endpoints without changing any system setting.
func (e *EchoCanceller) Probe() EchoCancelStatus {
	st := EchoCancelStatus{}
	err := withCOM(func() error {
		devs, defID, err := listRenderDevices()
		if err != nil {
			return err
		}
		var realDev renderDevice
		for _, d := range devs {
			if d.ID == defID {
				realDev = d
				break
			}
		}
		if realDev.ID == "" && len(devs) > 0 {
			realDev = devs[0]
		}
		st.RealDeviceName = realDev.Name
		if virt, ok := findVirtualSink(devs, realDev.ID); ok {
			st.Available = true
			st.VirtualDeviceName = virt.Name
		} else {
			st.Error = "не найден Steam Streaming Speakers или VB-Cable"
		}
		return nil
	})
	if err != nil {
		st.Error = err.Error()
	}
	return st
}

func (e *EchoCanceller) Status(enabled bool) EchoCancelStatus {
	e.mu.Lock()
	active := e.active
	realName := e.realDev.Name
	virtName := e.virtDev.Name
	lastErr := e.lastErr
	seen := make(map[string]bool)
	var apps []string
	for _, label := range e.pinnedPIDs {
		if !seen[label] {
			seen[label] = true
			apps = append(apps, label)
		}
	}
	leaks := append([]string(nil), e.leakApps...)
	e.mu.Unlock()

	if active {
		return EchoCancelStatus{
			Enabled:           enabled,
			Active:            true,
			Available:         true,
			RealDeviceName:    realName,
			VirtualDeviceName: virtName,
			PinnedApps:        apps,
			LeakApps:          leaks,
			Error:             lastErr,
		}
	}
	p := e.Probe()
	p.Enabled = enabled
	if lastErr != "" && p.Error == "" {
		p.Error = lastErr
	}
	return p
}

// Start activates Discord echo cancellation (idempotent).
func (e *EchoCanceller) Start() error {
	e.mu.Lock()
	if e.active {
		e.mu.Unlock()
		return nil
	}
	e.mu.Unlock()

	var realDev, virtDev renderDevice
	err := withCOM(func() error {
		devs, defID, err := listRenderDevices()
		if err != nil {
			return err
		}
		for _, d := range devs {
			if d.ID == defID {
				realDev = d
				break
			}
		}
		if realDev.ID == "" {
			return fmt.Errorf("не удалось определить основное аудиоустройство")
		}
		// Never treat the virtual sink itself as the real speaker target.
		if isVirtualSinkName(realDev.Name) {
			return fmt.Errorf("сейчас по умолчанию уже стоит виртуальное устройство (%s) — переключи звук на наушники/колонки", realDev.Name)
		}
		var ok bool
		virtDev, ok = findVirtualSink(devs, realDev.ID)
		if !ok {
			return fmt.Errorf("не найден Steam Streaming Speakers или VB-Cable")
		}
		return nil
	})
	if err != nil {
		e.mu.Lock()
		e.lastErr = err.Error()
		e.mu.Unlock()
		return err
	}

	_ = os.MkdirAll(e.stateDir, 0o700)
	pinned := make(map[uint32]string)
	if err := pinTargetProcesses(realDev.ID, pinned); err != nil {
		e.mu.Lock()
		e.lastErr = err.Error()
		e.mu.Unlock()
		return err
	}
	saveRestoreState(e.restorePath(), realDev, pinned)

	ctx, cancel := context.WithCancel(context.Background())
	mirrorReady := make(chan error, 1)

	e.mu.Lock()
	e.active = true
	e.realDev = realDev
	e.virtDev = virtDev
	e.pinnedPIDs = pinned
	e.lastErr = ""
	e.cancel = cancel
	e.mu.Unlock()

	e.wg.Add(2)
	go func() {
		defer e.wg.Done()
		runAudioMirror(ctx, virtDev.ID, realDev.ID, mirrorReady)
	}()
	go func() {
		defer e.wg.Done()
		e.pinMonitorLoop(ctx, realDev.ID)
	}()

	select {
	case merr := <-mirrorReady:
		if merr != nil {
			e.Stop()
			e.mu.Lock()
			e.lastErr = merr.Error()
			e.mu.Unlock()
			return merr
		}
	case <-time.After(3 * time.Second):
		e.Stop()
		err := fmt.Errorf("таймаут запуска WASAPI-моста")
		e.mu.Lock()
		e.lastErr = err.Error()
		e.mu.Unlock()
		return err
	}

	// Switch only Console & Multimedia to the virtual sink; leave Communications on real speakers.
	if err := withCOM(func() error {
		return setDefaultEndpointRoles(virtDev.ID, wca.EConsole, wca.EMultimedia)
	}); err != nil {
		e.Stop()
		e.mu.Lock()
		e.lastErr = err.Error()
		e.mu.Unlock()
		return fmt.Errorf("не удалось переключить звук на %s: %w", virtDev.Name, err)
	}
	return nil
}

// Stop restores the real speakers and removes per-app Discord pins (idempotent).
func (e *EchoCanceller) Stop() {
	e.mu.Lock()
	if !e.active {
		e.mu.Unlock()
		return
	}
	e.active = false
	cancel := e.cancel
	e.cancel = nil
	realDev := e.realDev
	pinnedCopy := make([]uint32, 0, len(e.pinnedPIDs))
	for pid := range e.pinnedPIDs {
		pinnedCopy = append(pinnedCopy, pid)
	}
	e.pinnedPIDs = make(map[uint32]string)
	e.leakApps = nil
	e.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	_ = withCOM(func() error {
		if realDev.ID != "" {
			_ = setDefaultEndpointRoles(realDev.ID, wca.EConsole, wca.EMultimedia)
		}
		if len(pinnedCopy) > 0 {
			if apc, err := openAudioPolicyConfig(); err == nil {
				defer apc.Release()
				for _, pid := range pinnedCopy {
					_ = apc.SetPersistedDefaultAudioEndpoint(pid, wca.ERender, wca.EConsole, "")
					_ = apc.SetPersistedDefaultAudioEndpoint(pid, wca.ERender, wca.EMultimedia, "")
					_ = apc.SetPersistedDefaultAudioEndpoint(pid, wca.ERender, wca.ECommunications, "")
				}
			}
		}
		return nil
	})

	e.wg.Wait()
	_ = os.Remove(e.restorePath())
}

func (e *EchoCanceller) pinMonitorLoop(ctx context.Context, realDeviceID string) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.mu.Lock()
			if !e.active {
				e.mu.Unlock()
				return
			}
			virtID := e.virtDev.ID
			snapshot := make(map[uint32]string, len(e.pinnedPIDs))
			for k, v := range e.pinnedPIDs {
				snapshot[k] = v
			}
			e.mu.Unlock()

			before := len(snapshot)
			_ = pinTargetProcesses(realDeviceID, snapshot)
			leaks := detectTargetAppsOnDevice(virtID)
			e.mu.Lock()
			e.leakApps = leaks
			if len(snapshot) != before {
				for k, v := range snapshot {
					e.pinnedPIDs[k] = v
				}
				saveRestoreState(e.restorePath(), e.realDev, e.pinnedPIDs)
			}
			e.mu.Unlock()
		}
	}
}

// detectTargetAppsOnDevice inspects active WASAPI render sessions on virtDeviceID
// to catch voice apps (e.g. Discord with experimental WebRTC ADM2) that bypassed
// Windows per-app AudioPolicyConfig and opened the virtual sink directly by GUID.
func detectTargetAppsOnDevice(virtDeviceID string) []string {
	if virtDeviceID == "" {
		return nil
	}
	targets, err := findTargetPIDs()
	if err != nil || len(targets) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	_ = withCOM(func() error {
		var mmde *wca.IMMDeviceEnumerator
		if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &mmde); err != nil {
			return err
		}
		defer mmde.Release()

		dev, err := getDeviceByID(mmde, virtDeviceID)
		if err != nil {
			return err
		}
		defer dev.Release()

		var asm *wca.IAudioSessionManager2
		if err := dev.Activate(wca.IID_IAudioSessionManager2, wca.CLSCTX_ALL, nil, &asm); err != nil {
			return err
		}
		defer asm.Release()

		var sessEnum *wca.IAudioSessionEnumerator
		if err := asm.GetSessionEnumerator(&sessEnum); err != nil {
			return err
		}
		defer sessEnum.Release()

		var count int
		if err := sessEnum.GetCount(&count); err != nil {
			return err
		}

		for i := 0; i < count; i++ {
			var ctrl *wca.IAudioSessionControl
			if err := sessEnum.GetSession(i, &ctrl); err != nil || ctrl == nil {
				continue
			}
			var state uint32
			_ = ctrl.GetState(&state)
			if state != wca.AudioSessionStateActive {
				ctrl.Release()
				continue
			}
			disp, qerr := ctrl.QueryInterface(wca.IID_IAudioSessionControl2)
			if qerr != nil || disp == nil {
				ctrl.Release()
				continue
			}
			ctrl2 := (*wca.IAudioSessionControl2)(unsafe.Pointer(disp))
			var spid uint32
			_ = ctrl2.GetProcessId(&spid)
			if label, ok := targets[spid]; ok {
				seen[label] = true
			}
			ctrl2.Release()
			ctrl.Release()
		}
		return nil
	})
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for label := range seen {
		out = append(out, label)
	}
	sort.Strings(out)
	return out
}

func saveRestoreState(path string, realDev renderDevice, pinned map[uint32]string) {
	pids := make([]uint32, 0, len(pinned))
	for pid := range pinned {
		pids = append(pids, pid)
	}
	b, err := json.MarshalIndent(restoreState{
		RealDeviceID:   realDev.ID,
		RealDeviceName: realDev.Name,
		PinnedPIDs:     pids,
	}, "", "  ")
	if err == nil {
		_ = os.WriteFile(path, b, 0o600)
	}
}

// --- COM / WinRT helpers ---

func withCOM(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, uintptr(ole.COINIT_MULTITHREADED))
	initialized := hr == 0 || hr == 1 // S_OK or S_FALSE
	if initialized {
		defer procCoUninitialize.Call()
	}
	return fn()
}

func listRenderDevices() ([]renderDevice, string, error) {
	var mmde *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &mmde); err != nil {
		return nil, "", err
	}
	defer mmde.Release()

	var defaultID string
	var defDev *wca.IMMDevice
	if err := mmde.GetDefaultAudioEndpoint(wca.ERender, wca.EConsole, &defDev); err == nil && defDev != nil {
		_ = defDev.GetId(&defaultID)
		defDev.Release()
	}

	var coll *wca.IMMDeviceCollection
	if err := mmde.EnumAudioEndpoints(wca.ERender, wca.DEVICE_STATE_ACTIVE, &coll); err != nil {
		return nil, defaultID, err
	}
	defer coll.Release()

	var count uint32
	if err := coll.GetCount(&count); err != nil {
		return nil, defaultID, err
	}

	devs := make([]renderDevice, 0, count)
	for i := uint32(0); i < count; i++ {
		var dev *wca.IMMDevice
		if err := coll.Item(i, &dev); err != nil || dev == nil {
			continue
		}
		var id string
		_ = dev.GetId(&id)
		name := readFriendlyName(dev)
		dev.Release()
		if id != "" {
			devs = append(devs, renderDevice{ID: id, Name: name})
		}
	}
	return devs, defaultID, nil
}

func readFriendlyName(dev *wca.IMMDevice) string {
	var ps *wca.IPropertyStore
	if err := dev.OpenPropertyStore(wca.STGM_READ, &ps); err != nil || ps == nil {
		return ""
	}
	defer ps.Release()
	var pv wca.PROPVARIANT
	if err := ps.GetValue(&wca.PKEY_Device_FriendlyName, &pv); err != nil {
		return ""
	}
	return pv.String()
}

func isVirtualSinkName(name string) bool {
	low := strings.ToLower(name)
	return strings.Contains(low, "steam streaming speakers") ||
		strings.Contains(low, "cable input") ||
		strings.Contains(low, "vb-audio")
}

func findVirtualSink(devs []renderDevice, realID string) (renderDevice, bool) {
	// Prefer Steam Streaming Speakers (already installed with Steam), then VB-Cable.
	for _, d := range devs {
		if d.ID != realID && strings.Contains(strings.ToLower(d.Name), "steam streaming speakers") {
			return d, true
		}
	}
	for _, d := range devs {
		low := strings.ToLower(d.Name)
		if d.ID != realID && (strings.Contains(low, "cable input") || strings.Contains(low, "vb-audio")) {
			return d, true
		}
	}
	return renderDevice{}, false
}

// setDefaultEndpointRoles invokes undocumented IPolicyConfig::SetDefaultEndpoint (vtable slot 13).
func setDefaultEndpointRoles(deviceID string, roles ...uint32) error {
	var ptr uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(clsidPolicyConfigClient)),
		0,
		uintptr(wca.CLSCTX_ALL),
		uintptr(unsafe.Pointer(iidIPolicyConfig)),
		uintptr(unsafe.Pointer(&ptr)),
	)
	if hr != 0 || ptr == 0 {
		return fmt.Errorf("CoCreateInstance(IPolicyConfig) failed: 0x%x", hr)
	}
	vtable := *(*[15]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(ptr))))
	defer syscall.SyscallN(vtable[2], ptr) // Release

	idPtr, err := windows.UTF16PtrFromString(deviceID)
	if err != nil {
		return err
	}
	for _, role := range roles {
		r, _, _ := syscall.SyscallN(vtable[13], ptr, uintptr(unsafe.Pointer(idPtr)), uintptr(role))
		if r != 0 {
			return fmt.Errorf("IPolicyConfig.SetDefaultEndpoint(role=%d) failed: 0x%x", role, r)
		}
	}
	return nil
}

type audioPolicyConfig struct {
	ptr    uintptr
	vtable *[28]uintptr
}

func openAudioPolicyConfig() (*audioPolicyConfig, error) {
	// RoInitialize(RO_INIT_MULTITHREADED=1) - ignore RPC_E_CHANGED_MODE.
	_, _, _ = procRoInitialize.Call(1)

	hClass, err := createHString(policyConfigClassName)
	if err != nil {
		return nil, err
	}
	defer deleteHString(hClass)

	var ptr uintptr
	for _, iid := range []*ole.GUID{iidAudioPolicy21H2, iidAudioPolicy1809} {
		hr, _, _ := procRoGetActivationFactory.Call(hClass, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&ptr)))
		if hr == 0 && ptr != 0 {
			vt := (*[28]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(ptr))))
			return &audioPolicyConfig{ptr: ptr, vtable: vt}, nil
		}
	}
	return nil, fmt.Errorf("RoGetActivationFactory(AudioPolicyConfig) unavailable on this Windows build")
}

func (a *audioPolicyConfig) Release() {
	if a != nil && a.ptr != 0 {
		syscall.SyscallN(a.vtable[2], a.ptr)
		a.ptr = 0
	}
}

func (a *audioPolicyConfig) SetPersistedDefaultAudioEndpoint(pid, flow, role uint32, deviceID string) error {
	var hDev uintptr
	if deviceID != "" {
		full := mmDevAPIPrefix + deviceID + devInterfaceRender
		var err error
		hDev, err = createHString(full)
		if err != nil {
			return err
		}
		defer deleteHString(hDev)
	}
	hr, _, _ := syscall.SyscallN(a.vtable[25], a.ptr, uintptr(pid), uintptr(flow), uintptr(role), hDev)
	if hr != 0 {
		return fmt.Errorf("SetPersistedDefaultAudioEndpoint(pid=%d) failed: 0x%x", pid, hr)
	}
	return nil
}

func createHString(s string) (uintptr, error) {
	u16, err := windows.UTF16FromString(s)
	if err != nil {
		return 0, err
	}
	var h uintptr
	hr, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&h)))
	if hr != 0 {
		return 0, fmt.Errorf("WindowsCreateString failed: 0x%x", hr)
	}
	return h, nil
}

func deleteHString(h uintptr) {
	if h != 0 {
		procWindowsDeleteString.Call(h)
	}
}

func pinTargetProcesses(realDeviceID string, pinned map[uint32]string) error {
	procs, err := findTargetPIDs()
	if err != nil {
		return err
	}
	if len(procs) == 0 {
		return nil
	}
	return withCOM(func() error {
		apc, err := openAudioPolicyConfig()
		if err != nil {
			return err
		}
		defer apc.Release()
		for pid, label := range procs {
			if _, already := pinned[pid]; already {
				continue
			}
			_ = apc.SetPersistedDefaultAudioEndpoint(pid, wca.ERender, wca.EConsole, realDeviceID)
			_ = apc.SetPersistedDefaultAudioEndpoint(pid, wca.ERender, wca.EMultimedia, realDeviceID)
			_ = apc.SetPersistedDefaultAudioEndpoint(pid, wca.ERender, wca.ECommunications, realDeviceID)
			pinned[pid] = label
		}
		return nil
	})
}

func findTargetPIDs() (map[uint32]string, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)

	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	out := make(map[uint32]string)
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		exe := strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))
		if label, ok := targetExcludedApps[exe]; ok {
			out[pe.ProcessID] = label
		}
	}
	return out, nil
}

// --- WASAPI Loopback-to-Render Bridge ---

func getDeviceByID(mmde *wca.IMMDeviceEnumerator, targetID string) (*wca.IMMDevice, error) {
	var coll *wca.IMMDeviceCollection
	if err := mmde.EnumAudioEndpoints(wca.ERender, wca.DEVICE_STATE_ACTIVE, &coll); err != nil {
		return nil, err
	}
	defer coll.Release()
	var count uint32
	if err := coll.GetCount(&count); err != nil {
		return nil, err
	}
	for i := uint32(0); i < count; i++ {
		var dev *wca.IMMDevice
		if err := coll.Item(i, &dev); err != nil || dev == nil {
			continue
		}
		var id string
		_ = dev.GetId(&id)
		if id == targetID {
			return dev, nil
		}
		dev.Release()
	}
	return nil, fmt.Errorf("audio device not found: %s", targetID)
}

func runAudioMirror(ctx context.Context, virtDeviceID, realDeviceID string, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, uintptr(ole.COINIT_MULTITHREADED))
	if hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}

	var mmde *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &mmde); err != nil {
		ready <- fmt.Errorf("WASAPI enumerator: %w", err)
		return
	}
	defer mmde.Release()

	virtDev, err := getDeviceByID(mmde, virtDeviceID)
	if err != nil {
		ready <- fmt.Errorf("open virtual sink: %w", err)
		return
	}
	defer virtDev.Release()

	realDev, err := getDeviceByID(mmde, realDeviceID)
	if err != nil {
		ready <- fmt.Errorf("open real speakers: %w", err)
		return
	}
	defer realDev.Release()

	var capClient, renClient *wca.IAudioClient
	if err := virtDev.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &capClient); err != nil {
		ready <- fmt.Errorf("activate capture client: %w", err)
		return
	}
	defer capClient.Release()

	if err := realDev.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &renClient); err != nil {
		ready <- fmt.Errorf("activate render client: %w", err)
		return
	}
	defer renClient.Release()

	wfx := wca.WAVEFORMATEX{
		WFormatTag:      waveFormatIEEEFloat,
		NChannels:       2,
		NSamplesPerSec:  48000,
		WBitsPerSample:  32,
		NBlockAlign:     8,
		NAvgBytesPerSec: 48000 * 8,
		CbSize:          0,
	}
	const bufDur = 400000 // 40ms in 100ns units
	const convFlags = wca.AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM | wca.AUDCLNT_STREAMFLAGS_SRC_DEFAULT_QUALITY

	if err := capClient.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, wca.AUDCLNT_STREAMFLAGS_LOOPBACK|convFlags, bufDur, 0, &wfx, nil); err != nil {
		ready <- fmt.Errorf("init loopback capture: %w", err)
		return
	}
	if err := renClient.Initialize(wca.AUDCLNT_SHAREMODE_SHARED, convFlags, bufDur, 0, &wfx, nil); err != nil {
		ready <- fmt.Errorf("init real render: %w", err)
		return
	}

	var renBufFrames uint32
	if err := renClient.GetBufferSize(&renBufFrames); err != nil {
		ready <- fmt.Errorf("render GetBufferSize: %w", err)
		return
	}

	var capture *wca.IAudioCaptureClient
	if err := capClient.GetService(wca.IID_IAudioCaptureClient, &capture); err != nil {
		ready <- fmt.Errorf("get IAudioCaptureClient: %w", err)
		return
	}
	defer capture.Release()

	var render *wca.IAudioRenderClient
	if err := renClient.GetService(wca.IID_IAudioRenderClient, &render); err != nil {
		ready <- fmt.Errorf("get IAudioRenderClient: %w", err)
		return
	}
	defer render.Release()

	if err := capClient.Start(); err != nil {
		ready <- fmt.Errorf("capture Start: %w", err)
		return
	}
	defer capClient.Stop()

	if err := renClient.Start(); err != nil {
		ready <- fmt.Errorf("render Start: %w", err)
		return
	}
	defer renClient.Stop()

	ready <- nil

	const bytesPerFrame = 8
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for {
				var packetFrames uint32
				if err := capture.GetNextPacketSize(&packetFrames); err != nil || packetFrames == 0 {
					break
				}
				var dataPtr *byte
				var framesRead, flags uint32
				if err := capture.GetBuffer(&dataPtr, &framesRead, &flags, nil, nil); err != nil {
					break
				}
				var padding uint32
				if err := renClient.GetCurrentPadding(&padding); err == nil && renBufFrames > padding && framesRead > 0 {
					toWrite := framesRead
					if avail := renBufFrames - padding; toWrite > avail {
						toWrite = avail
					}
					var outPtr *byte
					if err := render.GetBuffer(toWrite, &outPtr); err == nil && outPtr != nil {
						byteCount := int(toWrite) * bytesPerFrame
						dst := unsafe.Slice(outPtr, byteCount)
						if flags&wca.AUDCLNT_BUFFERFLAGS_SILENT != 0 || dataPtr == nil {
							clear(dst)
						} else {
							src := unsafe.Slice(dataPtr, byteCount)
							copy(dst, src)
						}
						_ = render.ReleaseBuffer(toWrite, 0)
					}
				}
				_ = capture.ReleaseBuffer(framesRead)
			}
		}
	}
}
