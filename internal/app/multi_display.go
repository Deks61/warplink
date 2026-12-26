package app

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"strings"
	"time"

	"github.com/local/warplink/internal/audio"
	"github.com/local/warplink/internal/cursor"
	"github.com/local/warplink/internal/engine"
	"github.com/local/warplink/internal/protocol"
	"github.com/local/warplink/internal/tunnel"
)

func displaysToMeta(ds []engine.DisplayInfo) []protocol.DisplayMeta {
	out := make([]protocol.DisplayMeta, 0, len(ds))
	for _, d := range ds {
		out = append(out, protocol.DisplayMeta{
			ID:         d.ID,
			Index:      d.Index,
			Name:       d.Name,
			GPU:        d.GPU,
			Primary:    d.Primary,
			Width:      d.Width,
			Height:     d.Height,
			PosX:       d.PosX,
			PosY:       d.PosY,
			RefreshHz:  d.RefreshHz,
			Resolution: d.Resolution,
		})
	}
	return out
}

// normalizeGuestPerms enforces mutual exclusion between real direct mouse capture
// (used for FPS/3D games) and the dual virtual working cursor (overlay + SendInput).
func normalizeGuestPerms(prev, next protocol.GuestPermissions) protocol.GuestPermissions {
	if !prev.Mouse && next.Mouse {
		next.VirtualCursor = false
		next.VirtualCursorClick = false
	} else if (!prev.VirtualCursor && next.VirtualCursor) || (!prev.VirtualCursorClick && next.VirtualCursorClick) {
		next.Mouse = false
		if next.VirtualCursorClick {
			next.VirtualCursor = true
		}
	} else if next.Mouse && (next.VirtualCursor || next.VirtualCursorClick) {
		next.VirtualCursor = false
		next.VirtualCursorClick = false
	}
	if !next.VirtualCursor {
		next.VirtualCursorClick = false
	}
	return next
}

func (s *WarpLinkService) ensureCursorOverlay() *cursor.OverlayManager {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cursorOverlay == nil {
		s.cursorOverlay = cursor.NewOverlayManager()
	}
	return s.cursorOverlay
}

func (s *WarpLinkService) ensureCursorInjector() *cursor.InputInjector {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cursorInjector == nil {
		s.cursorInjector = cursor.NewInputInjector()
	}
	return s.cursorInjector
}

func (s *WarpLinkService) ensureCursorTracker(cs *clientSession) *cursor.Tracker {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cursorTracker != nil {
		return s.cursorTracker
	}
	tr := cursor.NewTracker(func(pkt cursor.Packet) {
		s.sendClientCursorPacket(cs, pkt)
	})
	tr.Start()
	s.cursorTracker = tr
	return tr
}

func (s *WarpLinkService) stopCursorTracker() {
	s.mu.Lock()
	tr := s.cursorTracker
	s.cursorTracker = nil
	s.mu.Unlock()
	if tr != nil {
		tr.Close()
	}
}

func (s *WarpLinkService) sendClientCursorPacket(cs *clientSession, pkt cursor.Packet) {
	s.mu.RLock()
	active := s.cliSess == cs && cs != nil
	conn := cs.cursorConn
	s.mu.RUnlock()
	if !active || conn == nil {
		return
	}
	raw := cursor.EncodePacket(pkt)
	if w, ok := conn.(interface{ Write([]byte) (int, error) }); ok {
		if _, err := w.Write(raw[:]); err == nil {
			return
		}
	}
	raddr := net.UDPAddrFromAddrPort(netip.AddrPortFrom(netip.MustParseAddr(tunnel.TunnelHostIP), cursor.CursorUDPPort))
	_, _ = conn.WriteTo(raw[:], raddr)
}

func (s *WarpLinkService) startHostCursorUDP(hs *hostSession) {
	if hs == nil || hs.node == nil {
		return
	}
	pc, err := hs.node.Net().ListenUDPAddrPort(netip.AddrPortFrom(netip.MustParseAddr(tunnel.TunnelHostIP), cursor.CursorUDPPort))
	if err != nil {
		s.log("warn", fmt.Sprintf("UDP-канал виртуального курсора (%s) не открылся: %v", hs.clientName, err))
		return
	}
	s.mu.Lock()
	hs.cursorConn = pc
	s.mu.Unlock()

	om := s.ensureCursorOverlay()
	inj := s.ensureCursorInjector()
	go func() {
		buf := make([]byte, 128)
		for {
			n, _, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			pkt, err := cursor.DecodePacket(buf[:n])
			if err != nil {
				continue
			}
			s.mu.RLock()
			cur := s.hostSessions[hs.id]
			if cur == nil {
				s.mu.RUnlock()
				return
			}
			allowOverlay := cur.perms.VirtualCursor && !cur.perms.Mouse
			allowInject := allowOverlay && cur.perms.VirtualCursorClick
			name := cur.clientName
			color := cur.cursorColor
			s.mu.RUnlock()

			if !allowOverlay {
				om.RemoveGuest(fmt.Sprintf("%d", hs.id))
				inj.ReleaseSession(hs.id)
				continue
			}
			displays := engine.ListDisplays()
			om.UpdateGuest(fmt.Sprintf("%d", hs.id), name, color, pkt, displays)
			if allowInject {
				var target engine.DisplayInfo
				for _, d := range displays {
					if d.Index == int(pkt.DisplayIdx) {
						target = d
						break
					}
				}
				if target.Width <= 0 && len(displays) > 0 {
					target = displays[0]
				}
				if target.Width > 0 {
					ax, ay := cursor.ProjectToDesktop(pkt.NX, pkt.NY, target)
					inj.HandlePacket(hs.id, ax, ay, pkt)
				}
			} else {
				inj.ReleaseSession(hs.id)
			}
		}
	}()
}

func (s *WarpLinkService) pushCursorStateToGuest(sessionID uint32) {
	s.mu.RLock()
	hs := s.hostSessions[sessionID]
	if hs == nil {
		s.mu.RUnlock()
		return
	}
	msg := protocol.CursorStateMsg{
		SessionID:   sessionID,
		Enabled:     hs.perms.VirtualCursor && !hs.perms.Mouse,
		Interactive: hs.perms.VirtualCursor && hs.perms.VirtualCursorClick && !hs.perms.Mouse,
		RealMouse:   hs.perms.Mouse,
		ColorHex:    hs.cursorColor,
		GuestName:   hs.clientName,
	}
	s.mu.RUnlock()

	_ = s.sendWS(protocol.TypeCursorState, msg)
}

func (s *WarpLinkService) defaultSelectedDisplaysLocked() []string {
	displays := engine.ListDisplays()
	if len(displays) == 0 {
		return nil
	}
	if len(s.selectedDisplays) > 0 {
		// Filter out disconnected displays
		valid := make([]string, 0, len(s.selectedDisplays))
		for _, id := range s.selectedDisplays {
			for _, d := range displays {
				if strings.EqualFold(d.ID, id) {
					valid = append(valid, d.ID)
					break
				}
			}
		}
		if len(valid) > 0 {
			return valid
		}
	}
	for _, d := range displays {
		if d.Primary {
			return []string{d.ID}
		}
	}
	return []string{displays[0].ID}
}

func (s *WarpLinkService) activeDisplaySpecsLocked() []protocol.DisplayStreamSpec {
	displays := engine.ListDisplays()
	selected := s.defaultSelectedDisplaysLocked()
	byID := make(map[string]engine.DisplayInfo, len(displays))
	for _, d := range displays {
		byID[strings.ToUpper(d.ID)] = d
	}

	primaryPort := s.hostActivePort
	if primaryPort < 1029 {
		primaryPort = s.cfg.HostBasePort
	}
	if len(selected) == 0 {
		return []protocol.DisplayStreamSpec{{
			DisplayID: "primary",
			Index:     0,
			Name:      "Монитор 1",
			BasePort:  primaryPort,
			Width:     1920,
			Height:    1080,
			Primary:   true,
			HasAudio:  true,
		}}
	}

	specs := make([]protocol.DisplayStreamSpec, 0, len(selected))
	for i, id := range selected {
		d, ok := byID[strings.ToUpper(id)]
		if !ok {
			continue
		}
		port := primaryPort
		hasAudio := i == 0
		if i > 0 {
			if sec := s.secondaryHosts[d.ID]; sec != nil {
				port = sec.BasePort()
			} else {
				continue
			}
		}
		specs = append(specs, protocol.DisplayStreamSpec{
			DisplayID: d.ID,
			Index:     d.Index,
			Name:      d.Name,
			BasePort:  port,
			Width:     d.Width,
			Height:    d.Height,
			PosX:      d.PosX,
			PosY:      d.PosY,
			Primary:   i == 0,
			HasAudio:  hasAudio,
		})
	}
	return specs
}

func (s *WarpLinkService) broadcastDisplaysSync(reconnectPrimary bool) {
	s.mu.RLock()
	specs := s.activeDisplaySpecsLocked()
	allow := s.guestCanSwitchDisplay
	sids := make([]uint32, 0, len(s.hostSessions))
	for sid := range s.hostSessions {
		sids = append(sids, sid)
	}
	s.mu.RUnlock()

	meta := displaysToMeta(engine.ListDisplays())
	for _, sid := range sids {
		_ = s.sendWS(protocol.TypeDisplaysSync, protocol.DisplaysSyncMsg{
			SessionID:        sid,
			AllDisplays:      meta,
			ActiveStreams:    specs,
			GuestCanSwitch:   allow,
			ReconnectPrimary: reconnectPrimary,
		})
	}
}

func (s *WarpLinkService) sendDisplaysSyncTo(sessionID uint32, reconnectPrimary bool) {
	s.mu.RLock()
	specs := s.activeDisplaySpecsLocked()
	allow := s.guestCanSwitchDisplay
	s.mu.RUnlock()
	_ = s.sendWS(protocol.TypeDisplaysSync, protocol.DisplaysSyncMsg{
		SessionID:        sessionID,
		AllDisplays:      displaysToMeta(engine.ListDisplays()),
		ActiveStreams:    specs,
		GuestCanSwitch:   allow,
		ReconnectPrimary: reconnectPrimary,
	})
}

func (s *WarpLinkService) syncForwardersForSession(hs *hostSession, specs []protocol.DisplayStreamSpec) {
	if hs == nil || hs.node == nil {
		return
	}
	s.mu.Lock()
	if hs.extraForwarders == nil {
		hs.extraForwarders = make(map[string]*tunnel.HostForwarder)
	}
	wantExtra := make(map[string]int)
	for i, sp := range specs {
		if i == 0 {
			continue // primary forwarder is hs.forwarder
		}
		wantExtra[sp.DisplayID] = sp.BasePort
	}
	// Close removed extra forwarders
	for id, fw := range hs.extraForwarders {
		if _, ok := wantExtra[id]; !ok {
			if fw != nil {
				_ = fw.Close()
			}
			delete(hs.extraForwarders, id)
		}
	}
	s.mu.Unlock()

	for id, port := range wantExtra {
		s.mu.RLock()
		_, exists := hs.extraForwarders[id]
		s.mu.RUnlock()
		if exists {
			continue
		}
		fw, err := tunnel.StartHostForwarder(s.ctx, hs.node.Net(), netip.MustParseAddr(tunnel.TunnelHostIP), port, "127.0.0.1")
		if err != nil {
			s.log("error", fmt.Sprintf("HostForwarder для %s:%d не запустился: %v", id, port, err))
			continue
		}
		s.mu.Lock()
		hs.extraForwarders[id] = fw
		s.mu.Unlock()
	}
}

func (s *WarpLinkService) syncAllHostForwarders() {
	s.mu.RLock()
	specs := s.activeDisplaySpecsLocked()
	sessions := make([]*hostSession, 0, len(s.hostSessions))
	for _, hs := range s.hostSessions {
		sessions = append(sessions, hs)
	}
	s.mu.RUnlock()

	for _, hs := range sessions {
		s.syncForwardersForSession(hs, specs)
	}
}

func (s *WarpLinkService) stopSecondaryHosts() {
	s.mu.Lock()
	secs := s.secondaryHosts
	s.secondaryHosts = make(map[string]*engine.HostProcess)
	s.mu.Unlock()
	for _, p := range secs {
		if p != nil {
			p.Stop()
		}
	}
}

func (s *WarpLinkService) collectUsedHostPortsLocked() []int {
	used := make([]int, 0, 1+len(s.secondaryHosts))
	if s.hostActivePort >= 1029 {
		used = append(used, s.hostActivePort)
	} else if s.cfg.HostBasePort >= 1029 {
		used = append(used, s.cfg.HostBasePort)
	}
	for _, p := range s.secondaryHosts {
		if p != nil {
			used = append(used, p.BasePort())
		}
	}
	return used
}

// SetSelectedHostDisplays selects 1 monitor (single-window mode) or 2+ monitors (multi-instance Apollo mode).
func (s *WarpLinkService) SetSelectedHostDisplays(displayIDs []string) error {
	all := engine.ListDisplays()
	if len(all) == 0 {
		return fmt.Errorf("мониторы не обнаружены")
	}
	validByID := make(map[string]engine.DisplayInfo, len(all))
	for _, d := range all {
		validByID[strings.ToUpper(d.ID)] = d
	}

	seen := make(map[string]bool)
	cleaned := make([]string, 0, len(displayIDs))
	for _, raw := range displayIDs {
		k := strings.ToUpper(strings.TrimSpace(raw))
		if d, ok := validByID[k]; ok && !seen[k] {
			seen[k] = true
			cleaned = append(cleaned, d.ID)
		}
	}
	if len(cleaned) == 0 {
		cleaned = []string{all[0].ID}
	}

	s.mu.Lock()
	prevSelected := s.defaultSelectedDisplaysLocked()
	prevPrimary := ""
	if len(prevSelected) > 0 {
		prevPrimary = prevSelected[0]
	}
	s.selectedDisplays = cleaned
	hosting := s.hosting
	proc := s.hostProc
	mode := s.cfg.HostEngineMode
	adminUser := s.cfg.ApolloAdminUser
	adminPass := s.cfg.ApolloAdminPass
	appName := s.cfg.HostAppName
	s.mu.Unlock()

	primaryID := cleaned[0]
	reconnectPrimary := !strings.EqualFold(prevPrimary, primaryID)

	if hosting && proc != nil {
		// 1. Update primary Apollo instance output_name if changed.
		if reconnectPrimary {
			s.log("info", "Переключаю основной монитор Apollo на "+primaryID)
			if err := proc.RestartWithOutput(s.ctx, primaryID); err != nil {
				s.log("error", "Не удалось перезапустить Apollo на мониторе "+primaryID+": "+err.Error())
				return err
			}
		}

		// 2. Reconcile secondary Apollo instances (for display #2, #3...).
		wantSec := make(map[string]engine.DisplayInfo)
		for _, id := range cleaned[1:] {
			if d, ok := validByID[strings.ToUpper(id)]; ok {
				wantSec[d.ID] = d
			}
		}

		// Stop obsolete secondary instances.
		s.mu.Lock()
		var toStop []*engine.HostProcess
		for id, sp := range s.secondaryHosts {
			if _, ok := wantSec[id]; !ok {
				toStop = append(toStop, sp)
				delete(s.secondaryHosts, id)
			}
		}
		s.mu.Unlock()
		for _, sp := range toStop {
			sp.Stop()
		}

		// Start missing secondary instances.
		if len(wantSec) > 0 {
			rt := s.rt.Detect(mode)
			if rt.ActiveHostEngine == "" || rt.ActiveHostPath == "" {
				return fmt.Errorf("не найден Apollo/Sunshine для второго монитора")
			}
			for id, d := range wantSec {
				s.mu.RLock()
				_, exists := s.secondaryHosts[id]
				used := s.collectUsedHostPortsLocked()
				s.mu.RUnlock()
				if exists {
					continue
				}
				minPort := s.hostActivePort + 50
				if minPort < 48250 {
					minPort = 48250
				}
				secPort := tunnel.PickFreeHostBasePortExcluding(minPort, used)
				secDir := filepath.Join(filepath.Dir(s.rt.HostDir()), fmt.Sprintf("host_d%d", d.Index))
				s.log("info", fmt.Sprintf("Запуск доп. Apollo для %s (%s) на порту %d...", d.Name, d.ID, secPort))
				sp := engine.NewHostProcess(rt.ActiveHostPath, rt.ActiveHostEngine, secDir, engine.HostConfigOptions{
					BasePort:     secPort,
					AdminUser:    adminUser,
					AdminPass:    adminPass,
					AppName:      appName,
					PacketSize:   1200,
					OutputName:   d.ID,
					InstanceName: fmt.Sprintf("WarpLink Display %d", d.Index+1),
				})
				if err := sp.Start(s.ctx); err != nil {
					s.log("error", fmt.Sprintf("Не удалось запустить Apollo для %s: %v", d.Name, err))
					return err
				}
				s.mu.Lock()
				if s.secondaryHosts == nil {
					s.secondaryHosts = make(map[string]*engine.HostProcess)
				}
				s.secondaryHosts[id] = sp
				s.mu.Unlock()
			}
		}

		s.syncAllHostForwarders()
		s.broadcastDisplaysSync(reconnectPrimary)
	}

	s.emitSnapshot()
	return nil
}

// SwitchActiveDisplay switches the primary stream to a single display (Mode B).
func (s *WarpLinkService) SwitchActiveDisplay(displayID string) error {
	return s.SetSelectedHostDisplays([]string{displayID})
}

func (s *WarpLinkService) SetGuestCanSwitchDisplay(allow bool) error {
	s.mu.Lock()
	s.guestCanSwitchDisplay = allow
	s.mu.Unlock()
	s.broadcastDisplaysSync(false)
	s.emitSnapshot()
	return nil
}

func (s *WarpLinkService) handleIncomingSwitchDisplay(msg protocol.SwitchDisplayMsg) {
	s.mu.RLock()
	allowed := s.guestCanSwitchDisplay
	s.mu.RUnlock()
	if !allowed {
		s.log("warn", "Гость попытался переключить монитор, но это запрещено хостом")
		return
	}
	if len(msg.DisplayIDs) == 0 {
		return
	}
	if msg.Mode == "multi" {
		_ = s.SetSelectedHostDisplays(msg.DisplayIDs)
	} else {
		_ = s.SwitchActiveDisplay(msg.DisplayIDs[0])
	}
}

// RequestHostDisplaySwitch asks the host to switch the single stream window to displayID.
func (s *WarpLinkService) RequestHostDisplaySwitch(displayID string) error {
	s.mu.RLock()
	cs := s.cliSess
	allowed := s.guestCanSwitchRemote
	s.mu.RUnlock()
	if cs == nil || cs.id == 0 {
		return fmt.Errorf("нет активного подключения")
	}
	if !allowed {
		return fmt.Errorf("хост запретил переключение мониторов гостем")
	}
	return s.sendWS(protocol.TypeSwitchDisplay, protocol.SwitchDisplayMsg{
		SessionID:  cs.id,
		Mode:       "single",
		DisplayIDs: []string{displayID},
	})
}

// RequestHostMultiDisplay asks the host to stream multiple displays simultaneously.
func (s *WarpLinkService) RequestHostMultiDisplay(displayIDs []string) error {
	s.mu.RLock()
	cs := s.cliSess
	allowed := s.guestCanSwitchRemote
	s.mu.RUnlock()
	if cs == nil || cs.id == 0 {
		return fmt.Errorf("нет активного подключения")
	}
	if !allowed {
		return fmt.Errorf("хост запретил переключение мониторов гостем")
	}
	return s.sendWS(protocol.TypeSwitchDisplay, protocol.SwitchDisplayMsg{
		SessionID:  cs.id,
		Mode:       "multi",
		DisplayIDs: displayIDs,
	})
}

func (s *WarpLinkService) handleIncomingCursorState(msg protocol.CursorStateMsg) {
	s.mu.Lock()
	cs := s.cliSess
	s.cursorState = msg
	s.mu.Unlock()
	if cs == nil {
		return
	}
	if tr := s.ensureCursorTracker(cs); tr != nil {
		tr.SetEnabled(msg.Enabled && !msg.RealMouse)
		tr.SetInteractive(msg.Interactive && msg.Enabled && !msg.RealMouse)
	}
	s.emitSnapshot()
}

func (s *WarpLinkService) handleIncomingDisplaysSync(msg protocol.DisplaysSyncMsg) {
	s.mu.Lock()
	cs := s.cliSess
	s.remoteDisplays = msg.AllDisplays
	s.remoteActiveStreams = msg.ActiveStreams
	s.guestCanSwitchRemote = msg.GuestCanSwitch
	s.mu.Unlock()

	if cs != nil && cs.node != nil && cs.stage == "streaming" && len(msg.ActiveStreams) > 0 {
		go s.reconcileClientStreams(cs, msg.ActiveStreams, msg.ReconnectPrimary)
	}
	s.emitSnapshot()
}

func (s *WarpLinkService) startClientCursorUDP(cs *clientSession) {
	if cs == nil || cs.node == nil {
		return
	}
	raddr := netip.AddrPortFrom(netip.MustParseAddr(tunnel.TunnelHostIP), cursor.CursorUDPPort)
	conn, err := cs.node.Net().DialUDPAddrPort(netip.AddrPort{}, raddr)
	if err != nil {
		s.log("warn", "Не удалось открыть UDP-канал курсора: "+err.Error())
		return
	}
	s.mu.Lock()
	if s.cliSess != cs {
		s.mu.Unlock()
		_ = conn.Close()
		return
	}
	cs.cursorConn = conn
	enabled := s.cursorState.Enabled && !s.cursorState.RealMouse
	interactive := s.cursorState.Interactive && enabled
	s.mu.Unlock()

	tr := s.ensureCursorTracker(cs)
	tr.SetEnabled(enabled)
	tr.SetInteractive(interactive)
}

func (s *WarpLinkService) pairStreamIfNeeded(ctx context.Context, cs *clientSession, localIP string, basePort int, label string) error {
	hostUniqueID, err := waitForTunnelHTTP(ctx, localIP, basePort, 12*time.Second)
	if err != nil {
		return fmt.Errorf("туннель не ответил (%s): %w", label, err)
	}
	_ = s.moonlight.PruneStaleHosts(localIP, hostUniqueID)
	if s.moonlight.IsPaired(ctx, localIP, basePort) {
		return nil
	}

	pin := random4DigitPIN()
	pairCtx, pairCancel := context.WithTimeout(ctx, 20*time.Second)
	defer pairCancel()

	pairErrCh := make(chan error, 1)
	go func() {
		pairErrCh <- s.moonlight.Pair(pairCtx, localIP, basePort, pin)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(350 * time.Millisecond):
	}
	_ = s.sendWS(protocol.TypePairRequest, protocol.PairRequest{
		SessionID:  cs.id,
		PIN:        pin,
		ClientName: s.cfg.DeviceName,
	})

	var pairErr error
	var hostConfirmed bool
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case pr := <-cs.pairDone:
			if pr.OK {
				hostConfirmed = true
				select {
				case err := <-pairErrCh:
					pairErr = err
				case <-time.After(1200 * time.Millisecond):
					pairCancel()
				case <-ctx.Done():
					return ctx.Err()
				}
				goto done
			}
			s.log("warn", "Хост не смог подтвердить PIN: "+pr.Error)
		case err := <-pairErrCh:
			pairErr = err
			goto done
		case <-pairCtx.Done():
			pairErr = fmt.Errorf("таймаут авто-спаривания (20с)")
			goto done
		}
	}
done:
	if pairErr != nil && !hostConfirmed {
		low := strings.ToLower(pairErr.Error())
		if !strings.Contains(low, "already paired") && !strings.Contains(low, "уже") {
			return pairErr
		}
	}
	return nil
}

func (s *WarpLinkService) reconcileClientStreams(cs *clientSession, streams []protocol.DisplayStreamSpec, reconnectPrimary bool) {
	if cs == nil || cs.node == nil || len(streams) == 0 {
		return
	}
	ctx := cs.ctx
	if ctx == nil {
		ctx = s.ctx
	}
	want := make(map[string]protocol.DisplayStreamSpec, len(streams))
	for _, sp := range streams {
		want[sp.DisplayID] = sp
	}

	// Stop removed streams and close their proxies.
	s.mu.Lock()
	var removeIDs []string
	for id := range cs.extraProxies {
		if _, ok := want[id]; !ok {
			removeIDs = append(removeIDs, id)
		}
	}
	for _, id := range removeIDs {
		if p := cs.extraProxies[id]; p != nil {
			_ = p.Close()
		}
		delete(cs.extraProxies, id)
	}
	forceAbs := s.cursorState.Enabled && !s.cursorState.RealMouse
	s.mu.Unlock()

	for _, id := range removeIDs {
		s.moonlight.StopStreamForDisplay(id)
	}

	guestDisplays := engine.ListDisplays()
	total := len(streams)
	tracked := make([]cursor.TrackedWindow, 0, total)

	// Reconnect primary if its output_name changed.
	if reconnectPrimary {
		prim := streams[0]
		s.moonlight.StopStreamForDisplay("primary")
		time.Sleep(500 * time.Millisecond)
		if _, err := waitForTunnelHTTP(ctx, cs.localIP, prim.BasePort, 10*time.Second); err == nil {
			dmOverride := ""
			if total > 1 {
				dmOverride = "windowed"
			}
			pid, err := s.moonlight.StartStreamForDisplay(ctx, "primary", uint8(prim.Index), engine.StreamOptions{
				HostAddr:            cs.localIP,
				BasePort:            prim.BasePort,
				AppName:             cs.appName,
				Preset:              s.cfg.Stream,
				ForceAbsoluteMouse:  forceAbs,
				DisplayModeOverride: dmOverride,
			})
			if err == nil {
				go s.placeAndTrackMoonlight(ctx, cs, pid, 0, total, uint8(prim.Index), prim.Width, prim.Height, guestDisplays)
			}
		}
	}

	// Start any missing secondary streams.
	for i, sp := range streams {
		if i == 0 {
			continue
		}
		s.mu.RLock()
		_, hasProxy := cs.extraProxies[sp.DisplayID]
		s.mu.RUnlock()
		if hasProxy {
			continue
		}
		px, err := tunnel.StartClientProxy(ctx, cs.node.Net(), netip.MustParseAddr(tunnel.TunnelHostIP), sp.BasePort, "")
		if err != nil {
			s.log("error", fmt.Sprintf("Прокси для монитора %s не открылся: %v", sp.Name, err))
			continue
		}
		s.mu.Lock()
		if cs.extraProxies == nil {
			cs.extraProxies = make(map[string]*tunnel.ClientProxy)
		}
		cs.extraProxies[sp.DisplayID] = px
		s.mu.Unlock()

		// Pair secondary instance sequentially (using pairMu in MoonlightRunner).
		if err := s.pairStreamIfNeeded(ctx, cs, px.LocalIP(), sp.BasePort, sp.Name); err != nil {
			s.log("warn", fmt.Sprintf("Спаривание 2-го монитора (%s) не удалось: %v", sp.Name, err))
			continue
		}
		pid, err := s.moonlight.StartStreamForDisplay(ctx, sp.DisplayID, uint8(sp.Index), engine.StreamOptions{
			HostAddr:            px.LocalIP(),
			BasePort:            sp.BasePort,
			AppName:             cs.appName,
			Preset:              s.cfg.Stream,
			ForceAbsoluteMouse:  forceAbs,
			DisplayModeOverride: "windowed",
		})
		if err != nil {
			s.log("error", fmt.Sprintf("Запуск Moonlight для %s не удался: %v", sp.Name, err))
			continue
		}
		// Silence duplicate audio on secondary Moonlight windows via WASAPI.
		go func(targetPID uint32, dispName string) {
			if err := audio.MuteProcessAudio(ctx, targetPID); err != nil {
				s.log("warn", fmt.Sprintf("Не удалось заглушить звук доп. окна (%s): %v", dispName, err))
			}
		}(uint32(pid), sp.Name)

		go s.placeAndTrackMoonlight(ctx, cs, pid, i, total, uint8(sp.Index), sp.Width, sp.Height, guestDisplays)
		tracked = append(tracked, cursor.TrackedWindow{
			PID:        pid,
			DisplayIdx: uint8(sp.Index),
			StreamW:    sp.Width,
			StreamH:    sp.Height,
		})
	}
	if len(tracked) > 0 {
		s.refreshTrackerWindows()
	}
	s.emitSnapshot()
}

func (s *WarpLinkService) placeAndTrackMoonlight(ctx context.Context, cs *clientSession, pid, streamIdx, total int, dispIdx uint8, sw, sh int, guestDisplays []engine.DisplayInfo) {
	hwnd, ok := engine.PlaceMoonlightWindow(ctx, pid, streamIdx, total, guestDisplays)
	s.mu.Lock()
	if s.cliSess != cs {
		s.mu.Unlock()
		return
	}
	if ok {
		if cs.trackedHWNDs == nil {
			cs.trackedHWNDs = make(map[int]cursor.TrackedWindow)
		}
		cs.trackedHWNDs[pid] = cursor.TrackedWindow{
			PID:        pid,
			HWND:       hwnd,
			DisplayIdx: dispIdx,
			StreamW:    sw,
			StreamH:    sh,
		}
	}
	s.mu.Unlock()
	s.refreshTrackerWindows()
}

func (s *WarpLinkService) refreshTrackerWindows() {
	s.mu.RLock()
	cs := s.cliSess
	tr := s.cursorTracker
	if cs == nil || tr == nil {
		s.mu.RUnlock()
		return
	}
	ws := make([]cursor.TrackedWindow, 0, len(cs.trackedHWNDs))
	for _, w := range cs.trackedHWNDs {
		ws = append(ws, w)
	}
	s.mu.RUnlock()
	if len(ws) == 0 {
		for _, st := range s.moonlight.ActiveStreams() {
			ws = append(ws, cursor.TrackedWindow{
				PID:        st.PID,
				DisplayIdx: st.DisplayIdx,
				StreamW:    st.StreamW,
				StreamH:    st.StreamH,
			})
		}
	}
	tr.SetWindows(ws)
}

func (s *WarpLinkService) closeHostSessionResources(hs *hostSession) {
	if hs == nil {
		return
	}
	if hs.cursorConn != nil {
		_ = hs.cursorConn.Close()
	}
	for _, fw := range hs.extraForwarders {
		if fw != nil {
			_ = fw.Close()
		}
	}
	if hs.forwarder != nil {
		_ = hs.forwarder.Close()
	}
	if hs.node != nil {
		hs.node.Close()
	}
	s.mu.RLock()
	om := s.cursorOverlay
	inj := s.cursorInjector
	s.mu.RUnlock()
	if om != nil {
		om.RemoveGuest(fmt.Sprintf("%d", hs.id))
	}
	if inj != nil {
		inj.ReleaseSession(hs.id)
	}
}

// Keep net.PacketConn import referenced across build tags.
var _ net.PacketConn = nil
