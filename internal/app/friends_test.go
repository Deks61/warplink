package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/local/warplink/internal/auth"
	"github.com/local/warplink/internal/protocol"
)

func TestFriendsPersistenceAndSignedInvite(t *testing.T) {
	dirA := t.TempDir()
	cfgA, err := auth.LoadOrCreate(filepath.Join(dirA, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	svcA := NewWarpLinkService(cfgA, dirA)
	defer svcA.Shutdown()

	dirB := t.TempDir()
	cfgB, err := auth.LoadOrCreate(filepath.Join(dirB, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	svcB := NewWarpLinkService(cfgB, dirB)
	defer svcB.Shutdown()

	// Add friend & verify persistence + trusted lookup.
	added, err := svcA.AddOrUpdateFriend(Friend{
		DeviceID:      cfgB.DeviceID(),
		Name:          "MEGATRON3000",
		RadminIP:      "26.39.96.24",
		Trusted:       true,
		DefaultPreset: protocol.PermFullControl,
	})
	if err != nil {
		t.Fatal(err)
	}
	if trusted, preset := svcA.isTrustedFriend(cfgB.DeviceID()); !trusted || preset != protocol.PermFullControl {
		t.Fatalf("expected trusted friend with full_control, got trusted=%v preset=%s", trusted, preset)
	}

	svcA2 := NewWarpLinkService(cfgA, dirA)
	defer svcA2.Shutdown()
	if list := svcA2.ListFriends(); len(list) != 1 || list[0].ID != added.ID {
		t.Fatalf("expected friend persisted across reload, got %+v", list)
	}

	// Signed invite succeeds, tampered signature is rejected with 401.
	var received bool
	svcB.SetEmitter(func(name string, _ any) {
		if name == "app:friend_invite" {
			received = true
		}
	})
	id := newShortID()
	ts := time.Now().Unix()
	invStr := "26.148.178.180#123-456"
	sig, err := svcA.signCanonical(inviteCanonical(id, cfgA.DeviceID(), invStr, ts))
	if err != nil {
		t.Fatal(err)
	}
	goodPayload, _ := json.Marshal(FriendInvitePayload{
		ID:           id,
		FromDeviceID: cfgA.DeviceID(),
		FromName:     "ChillDeks",
		FromPubKey:   cfgA.PublicKeyB64,
		InviteString: invStr,
		Preset:       protocol.PermCoopGamepad,
		TS:           ts,
		Sig:          sig,
	})
	rr := httptest.NewRecorder()
	svcB.handleFriendInviteHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/friend/invite", bytes.NewReader(goodPayload)))
	if rr.Code != http.StatusOK || !received {
		t.Fatalf("expected valid signed invite accepted, code=%d received=%v", rr.Code, received)
	}

	badPayload, _ := json.Marshal(FriendInvitePayload{
		ID:           id,
		FromDeviceID: cfgA.DeviceID(),
		FromName:     "Attacker",
		FromPubKey:   cfgA.PublicKeyB64,
		InviteString: "26.99.99.99#666-666",
		TS:           ts,
		Sig:          sig,
	})
	rrBad := httptest.NewRecorder()
	svcB.handleFriendInviteHTTP(rrBad, httptest.NewRequest(http.MethodPost, "/api/friend/invite", bytes.NewReader(badPayload)))
	if rrBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected tampered invite rejected 401, got %d", rrBad.Code)
	}
}
