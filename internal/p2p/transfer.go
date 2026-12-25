package p2p

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	DefaultP2PPort = 8081
	TokenHeader    = "X-WarpLink-Token"
	chunkSize      = 256 * 1024
)

type ClipboardPayload struct {
	Kind   string `json:"kind"` // "text" | "png"
	Text   string `json:"text,omitempty"`
	Data64 string `json:"data_b64,omitempty"`
	Hash   string `json:"hash"`
}

type FileOffer struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	SenderName string `json:"sender_name"`
	StreamURL  string `json:"stream_url,omitempty"`
	LocalPath  string `json:"-"`
}

type TransferProgress struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Direction string  `json:"direction"` // "send" | "recv"
	Bytes     int64   `json:"bytes"`
	Total     int64   `json:"total"`
	Percent   float64 `json:"percent"`
	Status    string  `json:"status"` // "active" | "done" | "error"
	SavedPath string  `json:"saved_path,omitempty"`
	Error     string  `json:"error,omitempty"`
}

type Callbacks struct {
	OnClipboard func(kind string, text string, pngBytes []byte)
	OnFileOffer func(offer FileOffer)
	OnProgress  func(p TransferProgress)
}

type Hub struct {
	mu           sync.RWMutex
	token        string
	downloadDir  string
	cb           Callbacks
	offeredFiles map[string]FileOffer // outgoing files indexed by ID
	incoming     map[string]FileOffer // incoming offers indexed by ID
	lastClipHash string
	lastClipAt   time.Time
}

func NewHub(downloadDir string, cb Callbacks) *Hub {
	if downloadDir == "" {
		home, _ := os.UserHomeDir()
		downloadDir = filepath.Join(home, "Downloads", "WarpLink")
	}
	return &Hub{
		downloadDir:  downloadDir,
		cb:           cb,
		offeredFiles: make(map[string]FileOffer),
		incoming:     make(map[string]FileOffer),
	}
}

func (h *Hub) SetToken(token string) {
	h.mu.Lock()
	h.token = strings.TrimSpace(token)
	h.mu.Unlock()
}

func (h *Hub) Token() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.token
}

func (h *Hub) SetDownloadDir(dir string) {
	h.mu.Lock()
	h.downloadDir = dir
	h.mu.Unlock()
}

func (h *Hub) checkAuth(w http.ResponseWriter, r *http.Request) bool {
	h.mu.RLock()
	expected := h.token
	h.mu.RUnlock()
	got := strings.TrimSpace(r.Header.Get(TokenHeader))
	if expected == "" || len(got) != len(expected) || subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
		return false
	}
	return true
}

func ContentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// MarkLocalClipboardSent records the hash of clipboard content we already processed
// so auto-sync watchers do not bounce it back in a loop.
func (h *Hub) MarkLocalClipboard(hash string) {
	h.mu.Lock()
	h.lastClipHash = hash
	h.lastClipAt = time.Now()
	h.mu.Unlock()
}

func (h *Hub) ShouldIgnoreClipboard(hash string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return hash != "" && hash == h.lastClipHash && time.Since(h.lastClipAt) < 15*time.Second
}

func (h *Hub) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/p2p/clipboard", h.handleClipboard)
	mux.HandleFunc("/p2p/file/offer", h.handleFileOffer)
	mux.HandleFunc("/p2p/file/accept", h.handleFileAccept)
	mux.HandleFunc("/p2p/file/stream/", h.handleFileStream)
	return mux
}

func (h *Hub) handleClipboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !h.checkAuth(w, r) {
		return
	}
	var cp ClipboardPayload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024*1024)).Decode(&cp); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var raw []byte
	switch cp.Kind {
	case "text":
		raw = []byte(cp.Text)
	case "png":
		var err error
		raw, err = base64.StdEncoding.DecodeString(cp.Data64)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	default:
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	hash := ContentHash(raw)
	if h.ShouldIgnoreClipboard(hash) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "ignored": true})
		return
	}
	h.MarkLocalClipboard(hash)
	if cp.Kind == "text" {
		_ = WriteClipboardText(cp.Text)
	} else {
		_ = WriteClipboardPNG(raw)
	}
	if h.cb.OnClipboard != nil {
		h.cb.OnClipboard(cp.Kind, cp.Text, raw)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (h *Hub) handleFileOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !h.checkAuth(w, r) {
		return
	}
	var offer FileOffer
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&offer); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if offer.ID == "" || offer.Name == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// Sanitize filename to prevent path traversal.
	offer.Name = filepath.Base(offer.Name)

	h.mu.Lock()
	h.incoming[offer.ID] = offer
	h.mu.Unlock()
	if h.cb.OnFileOffer != nil {
		h.cb.OnFileOffer(offer)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (h *Hub) handleFileAccept(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !h.checkAuth(w, r) {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ID == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	h.mu.RLock()
	_, ok := h.offeredFiles[body.ID]
	h.mu.RUnlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "stream_path": "/p2p/file/stream/" + body.ID})
}

func (h *Hub) handleFileStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if !h.checkAuth(w, r) {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/p2p/file/stream/")
	h.mu.RLock()
	offer, ok := h.offeredFiles[id]
	h.mu.RUnlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	f, err := os.Open(offer.LocalPath)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, offer.Name))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", offer.Size))
	w.Header().Set("X-File-SHA256", offer.SHA256)

	buf := make([]byte, chunkSize)
	var sent int64
	lastPct := -1.0
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				h.emitProgress(TransferProgress{ID: id, Name: offer.Name, Direction: "send", Bytes: sent, Total: offer.Size, Status: "error", Error: werr.Error()})
				return
			}
			sent += int64(n)
			if h.cb.OnProgress != nil && offer.Size > 0 {
				pct := float64(sent*100) / float64(offer.Size)
				if pct-lastPct >= 1 || sent == offer.Size {
					lastPct = pct
					h.emitProgress(TransferProgress{ID: id, Name: offer.Name, Direction: "send", Bytes: sent, Total: offer.Size, Percent: pct, Status: "active"})
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			h.emitProgress(TransferProgress{ID: id, Name: offer.Name, Direction: "send", Bytes: sent, Total: offer.Size, Status: "error", Error: rerr.Error()})
			return
		}
	}
	h.emitProgress(TransferProgress{ID: id, Name: offer.Name, Direction: "send", Bytes: sent, Total: offer.Size, Percent: 100, Status: "done"})
}

func (h *Hub) emitProgress(p TransferProgress) {
	if h.cb.OnProgress != nil {
		h.cb.OnProgress(p)
	}
}

func (h *Hub) RegisterOutgoingFile(filePath, senderName string) (FileOffer, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return FileOffer{}, err
	}
	if info.IsDir() {
		return FileOffer{}, fmt.Errorf("выбран каталог; запакуй в zip перед отправкой")
	}
	f, err := os.Open(filePath)
	if err != nil {
		return FileOffer{}, err
	}
	defer f.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return FileOffer{}, err
	}
	var idBuf [8]byte
	_, _ = rand.Read(idBuf[:])
	id := hex.EncodeToString(idBuf[:])
	offer := FileOffer{
		ID:         id,
		Name:       filepath.Base(filePath),
		Size:       info.Size(),
		SHA256:     hex.EncodeToString(hasher.Sum(nil)),
		SenderName: senderName,
		StreamURL:  "/p2p/file/stream/" + id,
		LocalPath:  filePath,
	}
	h.mu.Lock()
	h.offeredFiles[id] = offer
	h.mu.Unlock()
	return offer, nil
}

func (h *Hub) GetIncomingOffer(id string) (FileOffer, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	o, ok := h.incoming[id]
	return o, ok
}

func (h *Hub) RejectIncomingOffer(id string) {
	h.mu.Lock()
	delete(h.incoming, id)
	h.mu.Unlock()
}

func (h *Hub) PushClipboard(ctx context.Context, cli *http.Client, peerBaseURL string, cp ClipboardPayload) error {
	if cli == nil {
		cli = &http.Client{Timeout: 8 * time.Second}
	}
	if cp.Hash == "" {
		if cp.Kind == "text" {
			cp.Hash = ContentHash([]byte(cp.Text))
		} else if b, err := base64.StdEncoding.DecodeString(cp.Data64); err == nil {
			cp.Hash = ContentHash(b)
		}
	}
	h.MarkLocalClipboard(cp.Hash)
	body, _ := json.Marshal(cp)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(peerBaseURL, "/")+"/p2p/clipboard", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(TokenHeader, h.Token())
	resp, err := cli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("peer rejected clipboard: HTTP %d", resp.StatusCode)
	}
	return nil
}

func (h *Hub) SendFileOffer(ctx context.Context, cli *http.Client, peerBaseURL string, offer FileOffer, myBaseURL string) error {
	if cli == nil {
		cli = &http.Client{Timeout: 10 * time.Second}
	}
	offer.StreamURL = strings.TrimRight(myBaseURL, "/") + "/p2p/file/stream/" + offer.ID
	body, _ := json.Marshal(offer)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(peerBaseURL, "/")+"/p2p/file/offer", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(TokenHeader, h.Token())
	resp, err := cli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("peer rejected file offer: HTTP %d", resp.StatusCode)
	}
	return nil
}

func (h *Hub) DownloadAcceptedOffer(ctx context.Context, cli *http.Client, offerID string, fallbackBaseURL string) (string, error) {
	offer, ok := h.GetIncomingOffer(offerID)
	if !ok {
		return "", fmt.Errorf("оффер файла не найден")
	}
	if cli == nil {
		cli = &http.Client{Timeout: 30 * time.Minute}
	}
	url := offer.StreamURL
	if fallbackBaseURL != "" && !strings.HasPrefix(url, "http") {
		url = strings.TrimRight(fallbackBaseURL, "/") + "/p2p/file/stream/" + offer.ID
	}
	if url == "" {
		url = strings.TrimRight(fallbackBaseURL, "/") + "/p2p/file/stream/" + offer.ID
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set(TokenHeader, h.Token())
	resp, err := cli.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ошибка скачивания файла: HTTP %d", resp.StatusCode)
	}

	h.mu.RLock()
	dir := h.downloadDir
	h.mu.RUnlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dstPath := filepath.Join(dir, filepath.Base(offer.Name))
	tmpPath := dstPath + ".part"
	out, err := os.Create(tmpPath)
	if err != nil {
		return "", err
	}

	hasher := sha256.New()
	buf := make([]byte, chunkSize)
	var received int64
	lastPct := -1.0
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				_ = os.Remove(tmpPath)
				return "", werr
			}
			hasher.Write(buf[:n])
			received += int64(n)
			if offer.Size > 0 {
				pct := float64(received*100) / float64(offer.Size)
				if pct-lastPct >= 1 || received == offer.Size {
					lastPct = pct
					h.emitProgress(TransferProgress{ID: offer.ID, Name: offer.Name, Direction: "recv", Bytes: received, Total: offer.Size, Percent: pct, Status: "active"})
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			_ = os.Remove(tmpPath)
			h.emitProgress(TransferProgress{ID: offer.ID, Name: offer.Name, Direction: "recv", Bytes: received, Total: offer.Size, Status: "error", Error: rerr.Error()})
			return "", rerr
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}

	gotHash := hex.EncodeToString(hasher.Sum(nil))
	if offer.SHA256 != "" && !strings.EqualFold(gotHash, offer.SHA256) {
		_ = os.Remove(tmpPath)
		err := fmt.Errorf("SHA-256 не совпал (ожидался %s, получен %s)", offer.SHA256, gotHash)
		h.emitProgress(TransferProgress{ID: offer.ID, Name: offer.Name, Direction: "recv", Bytes: received, Total: offer.Size, Status: "error", Error: err.Error()})
		return "", err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	h.RejectIncomingOffer(offerID)
	h.emitProgress(TransferProgress{ID: offer.ID, Name: offer.Name, Direction: "recv", Bytes: received, Total: offer.Size, Percent: 100, Status: "done", SavedPath: dstPath})
	return dstPath, nil
}
