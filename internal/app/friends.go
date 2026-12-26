package app

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/local/warplink/internal/doctor"
	"github.com/local/warplink/internal/engine"
	"github.com/local/warplink/internal/protocol"
)

// FriendsEvent wraps the live friend list as a JSON object so Wails v3 event
// dispatch never conflates a slice payload with positional arguments.
type FriendsEvent struct {
	Friends []FriendLiveStatus `json:"friends"`
}

type Friend struct {
	ID            string                    `json:"id"`
	DeviceID      string                    `json:"device_id,omitempty"`
	Name          string                    `json:"name"`
	RadminIP      string                    `json:"radmin_ip"`
	Trusted       bool                      `json:"trusted"`
	DefaultPreset protocol.PermissionPreset `json:"default_preset"`
	AddedAt       int64                     `json:"added_at"`
	LastSeen      int64                     `json:"last_seen,omitempty"`
}

type FriendLiveStatus struct {
	Friend
	Online     bool   `json:"online"`
	RTTMs      int64  `json:"rtt_ms"`
	Version    string `json:"version,omitempty"`
	RoomActive bool   `json:"room_active"`
	Hosting    bool   `json:"hosting"`
	GPU        string `json:"gpu,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	HasPreview bool   `json:"has_preview"`
}

type FriendPingResponse struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Version    string `json:"version"`
	RoomActive bool   `json:"room_active"`
	Hosting    bool   `json:"hosting"`
	GPU        string `json:"gpu,omitempty"`
	Resolution string `json:"resolution,omitempty"`
	HasPreview bool   `json:"has_preview"`
}

type FriendInvitePayload struct {
	ID           string                    `json:"id"`
	FromDeviceID string                    `json:"from_device_id"`
	FromName     string                    `json:"from_name"`
	FromIP       string                    `json:"from_ip,omitempty"`
	FromPubKey   string                    `json:"from_pubkey"`
	InviteString string                    `json:"invite_string"`
	Preset       protocol.PermissionPreset `json:"preset"`
	TS           int64                     `json:"ts"`
	Sig          string                    `json:"sig"`
}

type FriendKnockPayload struct {
	ID           string `json:"id"`
	FromDeviceID string `json:"from_device_id"`
	FromName     string `json:"from_name"`
	FromIP       string `json:"from_ip"`
	FromPubKey   string `json:"from_pubkey"`
	TS           int64  `json:"ts"`
	Sig          string `json:"sig"`
}

func (s *WarpLinkService) friendsPath() string {
	return filepath.Join(filepath.Dir(s.cfg.ConfigPath()), "friends.json")
}

func (s *WarpLinkService) loadFriends() {
	data, err := os.ReadFile(s.friendsPath())
	if err != nil {
		return
	}
	var list []Friend
	if err := json.Unmarshal(data, &list); err == nil {
		s.friends = list
	}
}

func (s *WarpLinkService) saveFriendsLocked() error {
	path := s.friendsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.friends, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func newShortID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (s *WarpLinkService) signCanonical(payload string) (string, error) {
	privBytes, err := base64.StdEncoding.DecodeString(s.cfg.PrivateKeyB64)
	if err != nil {
		return "", err
	}
	if len(privBytes) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("invalid private key length")
	}
	sig := ed25519.Sign(ed25519.PrivateKey(privBytes), []byte(payload))
	return base64.StdEncoding.EncodeToString(sig), nil
}

func verifyCanonicalSig(pubKeyB64, deviceID, payload, sigB64 string, ts int64) bool {
	now := time.Now().Unix()
	if ts < now-300 || ts > now+300 {
		return false
	}
	pub, err := base64.StdEncoding.DecodeString(pubKeyB64)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	h := sha256.Sum256(pub)
	expectedID := hex.EncodeToString(h[:12])
	if deviceID != "" && expectedID != deviceID {
		return false
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pub), []byte(payload), sig)
}

func inviteCanonical(id, fromID, inviteStr string, ts int64) string {
	return fmt.Sprintf("wl-invite:%s:%s:%s:%d", id, fromID, inviteStr, ts)
}

func knockCanonical(id, fromID, fromIP string, ts int64) string {
	return fmt.Sprintf("wl-knock:%s:%s:%s:%d", id, fromID, fromIP, ts)
}

func (s *WarpLinkService) ListFriends() []FriendLiveStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]FriendLiveStatus, 0, len(s.friends))
	for _, f := range s.friends {
		st := FriendLiveStatus{Friend: f}
		if live, ok := s.friendLive[f.ID]; ok {
			st.Online = live.Online
			st.RTTMs = live.RTTMs
			st.Version = live.Version
			st.RoomActive = live.RoomActive
			st.Hosting = live.Hosting
			st.GPU = live.GPU
			st.Resolution = live.Resolution
			st.HasPreview = live.HasPreview
		}
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (s *WarpLinkService) AddOrUpdateFriend(f Friend) (Friend, error) {
	f.Name = strings.TrimSpace(f.Name)
	f.RadminIP = strings.TrimSpace(f.RadminIP)
	if f.Name == "" || f.RadminIP == "" {
		return f, fmt.Errorf("укажи ник и Radmin IP друга")
	}
	if !f.DefaultPreset.Valid() {
		f.DefaultPreset = protocol.PermCoopGamepad
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if f.ID == "" {
		f.ID = newShortID()
		f.AddedAt = time.Now().Unix()
		s.friends = append(s.friends, f)
	} else {
		updated := false
		for i := range s.friends {
			if s.friends[i].ID == f.ID {
				f.AddedAt = s.friends[i].AddedAt
				if f.DeviceID == "" {
					f.DeviceID = s.friends[i].DeviceID
				}
				s.friends[i] = f
				updated = true
				break
			}
		}
		if !updated {
			if f.AddedAt == 0 {
				f.AddedAt = time.Now().Unix()
			}
			s.friends = append(s.friends, f)
		}
	}
	if err := s.saveFriendsLocked(); err != nil {
		return f, err
	}
	go s.pingFriendsOnce()
	return f, nil
}

func (s *WarpLinkService) DeleteFriend(id string) error {
	s.mu.Lock()
	next := make([]Friend, 0, len(s.friends))
	for _, f := range s.friends {
		if f.ID != id {
			next = append(next, f)
		}
	}
	s.friends = next
	delete(s.friendLive, id)
	err := s.saveFriendsLocked()
	s.mu.Unlock()
	s.emitFriends()
	return err
}

func (s *WarpLinkService) emitFriends() {
	s.emitEvent("app:friends", FriendsEvent{Friends: s.ListFriends()})
}

// RefreshFriends triggers an immediate parallel ping of all saved friends and returns the updated list.
func (s *WarpLinkService) RefreshFriends() []FriendLiveStatus {
	s.pingFriendsOnce()
	return s.ListFriends()
}

func (s *WarpLinkService) isTrustedFriend(deviceID string) (bool, protocol.PermissionPreset) {
	if deviceID == "" {
		return false, protocol.PermCoopGamepad
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if preset, ok := s.invitedDeviceIDs[deviceID]; ok {
		if !preset.Valid() {
			preset = protocol.PermCoopGamepad
		}
		return true, preset
	}
	for _, f := range s.friends {
		if f.DeviceID == deviceID && f.Trusted {
			preset := f.DefaultPreset
			if !preset.Valid() {
				preset = protocol.PermCoopGamepad
			}
			return true, preset
		}
	}
	return false, protocol.PermCoopGamepad
}

func (s *WarpLinkService) friendsPingLoop() {
	defer s.wg.Done()
	s.pingFriendsOnce()
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.refreshLocalPublicIP()
			s.pingFriendsOnce()
		}
	}
}

func (s *WarpLinkService) refreshLocalPublicIP() {
	pubIP, isRadmin := detectRadminOrLANIP()
	s.mu.Lock()
	changed := pubIP != s.localSrvIP || isRadmin != s.localSrvRadmin
	s.localSrvIP = pubIP
	s.localSrvRadmin = isRadmin
	srv := s.localSrv
	s.mu.Unlock()
	if changed {
		if srv != nil {
			srv.SetPublicHost(pubIP)
		}
		s.emitSnapshot()
	}
}

func (s *WarpLinkService) pingFriendsOnce() {
	if !s.pingMu.TryLock() {
		return
	}
	defer s.pingMu.Unlock()

	s.mu.RLock()
	list := make([]Friend, len(s.friends))
	copy(list, s.friends)
	s.mu.RUnlock()
	if len(list) == 0 {
		return
	}

	cli := &http.Client{Timeout: 2000 * time.Millisecond}
	var resMu sync.Mutex
	changed := false
	var wg sync.WaitGroup

	for _, f := range list {
		wg.Add(1)
		go func(f Friend) {
			defer wg.Done()
			start := time.Now()
			resp, err := cli.Get(fmt.Sprintf("http://%s:8080/api/friend/ping", f.RadminIP))
			var live FriendLiveStatus
			live.Friend = f
			var newDeviceID string
			if err == nil && resp.StatusCode == http.StatusOK {
				var pr FriendPingResponse
				if derr := json.NewDecoder(resp.Body).Decode(&pr); derr == nil {
					live.Online = true
					live.RTTMs = time.Since(start).Milliseconds()
					live.Version = pr.Version
					live.RoomActive = pr.RoomActive
					live.Hosting = pr.Hosting
					live.GPU = pr.GPU
					live.Resolution = pr.Resolution
					live.HasPreview = pr.HasPreview
					if pr.DeviceID != "" && pr.DeviceID != f.DeviceID {
						newDeviceID = pr.DeviceID
					}
				}
				_ = resp.Body.Close()
			} else if resp != nil {
				_ = resp.Body.Close()
			}

			s.mu.Lock()
			if newDeviceID != "" {
				for i := range s.friends {
					if s.friends[i].ID == f.ID {
						s.friends[i].DeviceID = newDeviceID
						live.DeviceID = newDeviceID
						_ = s.saveFriendsLocked()
						break
					}
				}
			}
			prev := s.friendLive[f.ID]
			s.friendLive[f.ID] = live
			localChanged := prev.Online != live.Online || prev.RoomActive != live.RoomActive || prev.Hosting != live.Hosting || prev.RTTMs != live.RTTMs || prev.Version != live.Version || prev.DeviceID != live.DeviceID
			if live.Online {
				for i := range s.friends {
					if s.friends[i].ID == f.ID {
						s.friends[i].LastSeen = time.Now().Unix()
						break
					}
				}
			}
			s.mu.Unlock()

			if localChanged {
				resMu.Lock()
				changed = true
				resMu.Unlock()
			}
		}(f)
	}
	wg.Wait()

	if changed {
		s.emitFriends()
	}
}

func (s *WarpLinkService) handleFriendPingHTTP(w http.ResponseWriter, _ *http.Request) {
	gpu, res := engine.PrimaryGPUAndMode()
	s.mu.RLock()
	resp := FriendPingResponse{
		DeviceID:   s.cfg.DeviceID(),
		DeviceName: s.cfg.DeviceName,
		Version:    AppVersion,
		RoomActive: s.roomActive,
		Hosting:    s.hosting,
		GPU:        gpu,
		Resolution: res,
		HasPreview: s.cfg.SharePreview,
	}
	s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *WarpLinkService) getSelfPreviewBytes() []byte {
	s.mu.RLock()
	if len(s.previewCache) > 0 && time.Since(s.previewCacheAt) < 15*time.Second {
		cp := make([]byte, len(s.previewCache))
		copy(cp, s.previewCache)
		s.mu.RUnlock()
		return cp
	}
	s.mu.RUnlock()

	data, err := engine.CaptureScreenPreviewJPEG(480, 270)
	if err != nil || len(data) == 0 {
		return nil
	}
	s.mu.Lock()
	s.previewCache = make([]byte, len(data))
	copy(s.previewCache, data)
	s.previewCacheAt = time.Now()
	s.mu.Unlock()
	return data
}

func (s *WarpLinkService) handleFriendPreviewHTTP(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	allowed := s.cfg.SharePreview
	s.mu.RUnlock()
	if !allowed {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	data := s.getSelfPreviewBytes()
	if len(data) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// GetSelfPreview returns a cached 480x270 JPEG data URL of the local primary monitor.
func (s *WarpLinkService) GetSelfPreview() string {
	data := s.getSelfPreviewBytes()
	if len(data) == 0 {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data)
}

// GetFriendPreview fetches a friend's 16:9 screen thumbnail over Radmin HTTP (:8080/api/friend/preview).
func (s *WarpLinkService) GetFriendPreview(friendID string) string {
	f, ok := s.findFriendByID(friendID)
	if !ok || f.RadminIP == "" {
		return ""
	}
	cli := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := cli.Get(fmt.Sprintf("http://%s:8080/api/friend/preview", f.RadminIP))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil || len(raw) < 128 {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw)
}

func remoteHostIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(remoteAddr)
}

func isWeakIP(ip string) bool {
	ip = strings.TrimSpace(ip)
	return ip == "" || ip == "127.0.0.1" || ip == "::1" || ip == "26.0.0.0" || strings.HasPrefix(ip, "169.254.")
}

func formatInviteWithHost(hostIP, code string) string {
	code = strings.TrimSpace(code)
	if strings.Contains(code, "#") {
		return code
	}
	hostIP = strings.TrimSpace(hostIP)
	if hostIP == "" || hostIP == "127.0.0.1" {
		return code
	}
	return fmt.Sprintf("%s#%s", hostIP, code)
}

func (s *WarpLinkService) handleFriendInviteHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var inv FriendInvitePayload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&inv); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !verifyCanonicalSig(inv.FromPubKey, inv.FromDeviceID, inviteCanonical(inv.ID, inv.FromDeviceID, inv.InviteString, inv.TS), inv.Sig, inv.TS) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid signature"})
		return
	}
	// Backfill <remoteIP># if a legacy sender passed only the bare 6-digit room code.
	if !strings.Contains(inv.InviteString, "#") {
		rip := remoteHostIP(r.RemoteAddr)
		if !isWeakIP(rip) {
			inv.InviteString = formatInviteWithHost(rip, inv.InviteString)
			if isWeakIP(inv.FromIP) {
				inv.FromIP = rip
			}
		} else if !isWeakIP(inv.FromIP) {
			inv.InviteString = formatInviteWithHost(inv.FromIP, inv.InviteString)
		}
	}
	s.emitEvent("app:friend_invite", inv)
	s.log("info", fmt.Sprintf("Инвайт от друга %s: %s", inv.FromName, inv.InviteString))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "delivered": true})
}

func (s *WarpLinkService) handleFriendKnockHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var kn FriendKnockPayload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&kn); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !verifyCanonicalSig(kn.FromPubKey, kn.FromDeviceID, knockCanonical(kn.ID, kn.FromDeviceID, kn.FromIP, kn.TS), kn.Sig, kn.TS) {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid signature"})
		return
	}
	// Prefer real HTTP peer IP when FromIP is weak or non-Radmin while RemoteAddr is 26.x.
	rip := remoteHostIP(r.RemoteAddr)
	if !isWeakIP(rip) && (isWeakIP(kn.FromIP) || (strings.HasPrefix(rip, "26.") && !strings.HasPrefix(kn.FromIP, "26."))) {
		kn.FromIP = rip
	}
	s.mu.Lock()
	s.pendingKnocks[kn.ID] = kn
	s.mu.Unlock()
	s.emitEvent("app:friend_knock", kn)
	s.log("info", fmt.Sprintf("Друг %s (%s) стучится в комнату", kn.FromName, kn.FromIP))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "delivered": true})
}

func (s *WarpLinkService) findFriendByID(id string) (Friend, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, f := range s.friends {
		if f.ID == id {
			return f, true
		}
	}
	return Friend{}, false
}

func (s *WarpLinkService) InviteFriend(id string) error {
	f, ok := s.findFriendByID(id)
	if !ok {
		return fmt.Errorf("друг не найден")
	}
	s.mu.RLock()
	active := s.roomActive
	code := s.roomCode
	preset := s.roomPreset
	s.mu.RUnlock()
	if !active || code == "" {
		preset = f.DefaultPreset
		if !preset.Valid() {
			preset = protocol.PermCoopGamepad
		}
		var err error
		code, err = s.CreateRoom(preset, s.cfg.HostAppName)
		if err != nil {
			return err
		}
	}
	if f.DeviceID != "" {
		s.mu.Lock()
		if s.invitedDeviceIDs == nil {
			s.invitedDeviceIDs = make(map[string]protocol.PermissionPreset)
		}
		s.invitedDeviceIDs[f.DeviceID] = preset
		s.mu.Unlock()
	}
	myIP, _ := detectRadminOrLANIP()
	return s.sendInviteToIP(f.RadminIP, formatInviteWithHost(myIP, code), preset)
}

func (s *WarpLinkService) sendInviteToIP(targetIP, inviteStr string, preset protocol.PermissionPreset) error {
	myIP, _ := detectRadminOrLANIP()
	id := newShortID()
	ts := time.Now().Unix()
	fromID := s.cfg.DeviceID()
	sig, err := s.signCanonical(inviteCanonical(id, fromID, inviteStr, ts))
	if err != nil {
		return err
	}
	body, _ := json.Marshal(FriendInvitePayload{
		ID:           id,
		FromDeviceID: fromID,
		FromName:     s.cfg.DeviceName,
		FromIP:       myIP,
		FromPubKey:   s.cfg.PublicKeyB64,
		InviteString: inviteStr,
		Preset:       preset,
		TS:           ts,
		Sig:          sig,
	})
	cli := &http.Client{Timeout: 4 * time.Second}
	resp, err := cli.Post(fmt.Sprintf("http://%s:8080/api/friend/invite", targetIP), "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("друг %s недоступен: %w", targetIP, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ошибка отправки инвайта (HTTP %d)", resp.StatusCode)
	}
	s.log("info", fmt.Sprintf("Инвайт отправлен другу %s", targetIP))
	return nil
}

func (s *WarpLinkService) KnockFriend(id string) error {
	f, ok := s.findFriendByID(id)
	if !ok {
		return fmt.Errorf("друг не найден")
	}
	myIP, _ := detectRadminOrLANIP()
	knID := newShortID()
	ts := time.Now().Unix()
	fromID := s.cfg.DeviceID()
	sig, err := s.signCanonical(knockCanonical(knID, fromID, myIP, ts))
	if err != nil {
		return err
	}
	body, _ := json.Marshal(FriendKnockPayload{
		ID:           knID,
		FromDeviceID: fromID,
		FromName:     s.cfg.DeviceName,
		FromIP:       myIP,
		FromPubKey:   s.cfg.PublicKeyB64,
		TS:           ts,
		Sig:          sig,
	})
	cli := &http.Client{Timeout: 4 * time.Second}
	resp, err := cli.Post(fmt.Sprintf("http://%s:8080/api/friend/knock", f.RadminIP), "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("друг %s оффлайн: %w", f.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("не удалось постучаться (HTTP %d)", resp.StatusCode)
	}
	s.log("info", fmt.Sprintf("Постучался к %s", f.Name))
	return nil
}

func (s *WarpLinkService) AcceptFriendInvite(inviteString string) error {
	return s.JoinRoom(inviteString)
}

func (s *WarpLinkService) AcceptFriendKnock(knockID string, preset protocol.PermissionPreset) error {
	s.mu.Lock()
	kn, ok := s.pendingKnocks[knockID]
	delete(s.pendingKnocks, knockID)
	active := s.roomActive
	code := s.roomCode
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("запрос устарел")
	}
	if !preset.Valid() {
		preset = protocol.PermCoopGamepad
	}
	if !active || code == "" {
		var err error
		code, err = s.CreateRoom(preset, s.cfg.HostAppName)
		if err != nil {
			return err
		}
	}
	if kn.FromDeviceID != "" {
		s.mu.Lock()
		if s.invitedDeviceIDs == nil {
			s.invitedDeviceIDs = make(map[string]protocol.PermissionPreset)
		}
		s.invitedDeviceIDs[kn.FromDeviceID] = preset
		s.mu.Unlock()
	}
	myIP, _ := detectRadminOrLANIP()
	return s.sendInviteToIP(kn.FromIP, formatInviteWithHost(myIP, code), preset)
}

// RespondJoinRequest sends the host's approve/deny decision for a pending room join.
func (s *WarpLinkService) RespondJoinRequest(pendingID string, approved bool, preset protocol.PermissionPreset, trustFriend bool) error {
	s.mu.Lock()
	req, ok := s.pendingApprovals[pendingID]
	delete(s.pendingApprovals, pendingID)
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("запрос уже обработан или истёк")
	}
	if !preset.Valid() {
		preset = req.Preset
	}
	if approved && trustFriend && req.ClientID != "" {
		realIP := strings.TrimSpace(req.RemoteIP)
		if hostOnly, _, err := net.SplitHostPort(realIP); err == nil && hostOnly != "" {
			realIP = hostOnly
		}
		s.mu.Lock()
		found := false
		for i := range s.friends {
			if s.friends[i].DeviceID == req.ClientID {
				s.friends[i].Trusted = true
				s.friends[i].DefaultPreset = preset
				if !isWeakIP(realIP) {
					s.friends[i].RadminIP = realIP
				}
				found = true
				break
			}
		}
		if !found {
			s.friends = append(s.friends, Friend{
				ID:            newShortID(),
				DeviceID:      req.ClientID,
				Name:          req.ClientName,
				RadminIP:      realIP,
				Trusted:       true,
				DefaultPreset: preset,
				AddedAt:       time.Now().Unix(),
			})
		}
		_ = s.saveFriendsLocked()
		s.mu.Unlock()
		s.emitFriends()
		if !isWeakIP(realIP) {
			go s.pingFriendsOnce()
		}
	}
	return s.sendWS(protocol.TypeJoinDecision, protocol.JoinDecision{
		PendingID: pendingID,
		Approved:  approved,
		Preset:    preset,
	})
}

func (s *WarpLinkService) onPanicHotkey() {
	s.mu.Lock()
	now := time.Now()
	isDouble := !s.lastPanicAt.IsZero() && now.Sub(s.lastPanicAt) <= 1500*time.Millisecond
	s.lastPanicAt = now
	sids := make([]uint32, 0, len(s.hostSessions))
	for sid := range s.hostSessions {
		sids = append(sids, sid)
	}
	inj := s.cursorInjector
	s.mu.Unlock()

	if inj != nil {
		inj.ReleaseAll()
	}
	if len(sids) == 0 {
		return
	}
	if isDouble {
		for _, sid := range sids {
			_ = s.KickGuest(sid)
		}
		beepWarning(true)
		s.log("warn", "ПАНИКА (x2): все гости отключены!")
		s.emitEvent("app:panic", map[string]any{"level": "kicked", "count": len(sids)})
		return
	}
	for _, sid := range sids {
		s.mu.RLock()
		hs := s.hostSessions[sid]
		var keepPad bool
		if hs != nil {
			keepPad = hs.perms.Gamepad
		}
		s.mu.RUnlock()
		_ = s.UpdateGuestPermissions(sid, protocol.GuestPermissions{
			Gamepad:            keepPad,
			Keyboard:           false,
			Mouse:              false,
			VirtualCursor:      true,
			VirtualCursorClick: false,
		})
	}
	beepWarning(false)
	s.log("warn", "ПАНИКА: мышь и клавиатура отобраны у всех гостей (нажми Ctrl+Alt+Z ещё раз для кика)")
	s.emitEvent("app:panic", map[string]any{"level": "revoked", "count": len(sids)})
}

func (s *WarpLinkService) buildDoctorEnv() doctor.Environment {
	ip, isRadmin := detectRadminOrLANIP()
	exe, _ := os.Executable()
	s.mu.RLock()
	running := s.localSrvRunning
	basePort := s.cfg.HostBasePort
	engineMode := s.cfg.HostEngineMode
	s.mu.RUnlock()
	return doctor.Environment{
		HostDir:         s.rt.HostDir(),
		Runtime:         s.rt.Detect(engineMode),
		Moonlight:       s.moonlight,
		EchoCancel:      s.echoCancel,
		HostBasePort:    basePort,
		LocalSrvRunning: running,
		RadminIP:        ip,
		IsRadmin:        isRadmin,
		ExecutablePath:  exe,
		UpdateHostPort: func(newPort int) error {
			s.mu.Lock()
			s.cfg.HostBasePort = newPort
			err := s.cfg.Save()
			s.mu.Unlock()
			if err == nil && s.IsHostingActive() {
				s.StopHosting()
				_ = s.StartHosting()
			}
			s.emitSnapshot()
			return err
		},
	}
}

func (s *WarpLinkService) RunDoctor() doctor.DoctorReport {
	return doctor.Run(s.buildDoctorEnv())
}

func (s *WarpLinkService) FixDoctorItem(id string) (doctor.DoctorReport, error) {
	return doctor.Fix(s.buildDoctorEnv(), id)
}

func (s *WarpLinkService) FixAllDoctor() (doctor.DoctorReport, error) {
	return doctor.FixAll(s.buildDoctorEnv())
}

func (s *WarpLinkService) onOverlayHotkey() {
	s.toggleOverlayInteractive()
}

