package p2p

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestP2PFileStreamingSHA256AndTokenAuth(t *testing.T) {
	senderDir := t.TempDir()
	recvDir := t.TempDir()

	// Create ~1.5 MB payload to exercise multi-chunk 256 KB streaming.
	srcFile := filepath.Join(senderDir, "modpack.zip")
	payload := bytes.Repeat([]byte("WARPLINK-P2P-STREAM-CHUNK-0123456789\n"), 42000)
	if err := os.WriteFile(srcFile, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	var gotOffer FileOffer
	var doneProgress TransferProgress
	sender := NewHub(senderDir, Callbacks{})
	receiver := NewHub(recvDir, Callbacks{
		OnFileOffer: func(o FileOffer) { gotOffer = o },
		OnProgress: func(p TransferProgress) {
			if p.Status == "done" {
				doneProgress = p
			}
		},
	})
	sender.SetToken("secret-token-abc")
	receiver.SetToken("secret-token-abc")

	tsSender := httptest.NewServer(sender.Handler())
	defer tsSender.Close()
	tsReceiver := httptest.NewServer(receiver.Handler())
	defer tsReceiver.Close()

	// Unauthorized request must return 401.
	resp, err := http.Get(tsSender.URL + "/p2p/file/stream/none")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	offer, err := sender.RegisterOutgoingFile(srcFile, "ChillDeks")
	if err != nil {
		t.Fatal(err)
	}
	if err := receiver.SendFileOffer(context.Background(), tsReceiver.Client(), tsReceiver.URL, offer, tsSender.URL); err != nil {
		t.Fatal(err)
	}
	if gotOffer.ID != offer.ID || gotOffer.Name != "modpack.zip" {
		t.Fatalf("unexpected offer received: %+v", gotOffer)
	}

	saved, err := receiver.DownloadAcceptedOffer(context.Background(), tsSender.Client(), offer.ID, tsSender.URL)
	if err != nil {
		t.Fatalf("DownloadAcceptedOffer failed: %v", err)
	}
	gotBytes, err := os.ReadFile(saved)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotBytes, payload) {
		t.Fatalf("downloaded file mismatch: got %d want %d", len(gotBytes), len(payload))
	}
	if doneProgress.Status != "done" || doneProgress.Percent != 100 {
		t.Fatalf("expected done progress 100%%, got %+v", doneProgress)
	}
}

func TestClipboardLoopPrevention(t *testing.T) {
	hub := NewHub(t.TempDir(), Callbacks{})
	hash := ContentHash([]byte("hello friends"))
	hub.MarkLocalClipboard(hash)
	if !hub.ShouldIgnoreClipboard(hash) {
		t.Fatal("expected recently marked clipboard hash to be ignored")
	}
	if hub.ShouldIgnoreClipboard(ContentHash([]byte("different text"))) {
		t.Fatal("expected different text NOT to be ignored")
	}
}
