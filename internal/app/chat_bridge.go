package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/local/warplink/internal/protocol"
)

const (
	LocalBridgeAddr = "127.0.0.1:48299"
	maxChatHistory  = 200
)

// GetChatMessages returns the in-memory chat history for the current session.
func (s *WarpLinkService) GetChatMessages() []protocol.ChatMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]protocol.ChatMessage, len(s.chatMessages))
	copy(out, s.chatMessages)
	return out
}

// ClearChat empties the local chat history.
func (s *WarpLinkService) ClearChat() {
	s.mu.Lock()
	s.chatMessages = nil
	s.mu.Unlock()
	s.emitEvent("app:chat_clear", true)
}

// SendChatMessage sends a user chat message to the active peer(s).
func (s *WarpLinkService) SendChatMessage(text string) (protocol.ChatMessage, error) {
	return s.SendChatMessageEx(text, "", false)
}

// SendChatMessageEx sends a chat message with an optional custom sender name and AI badge.
func (s *WarpLinkService) SendChatMessageEx(text, senderName string, isAI bool) (protocol.ChatMessage, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return protocol.ChatMessage{}, fmt.Errorf("пустое сообщение")
	}
	if len(text) > 4000 {
		text = text[:4000]
	}

	s.mu.RLock()
	myID := s.cfg.DeviceID()
	if strings.TrimSpace(senderName) == "" {
		senderName = s.cfg.DeviceName
	}
	var sessionID uint32
	var roomCode string
	if s.cliSess != nil && s.cliSess.id != 0 {
		sessionID = s.cliSess.id
		roomCode = s.cliSess.roomCode
	} else {
		roomCode = s.roomCode
		if len(s.hostSessions) == 1 {
			for sid := range s.hostSessions {
				sessionID = sid
			}
		}
	}
	hasPeer := (s.cliSess != nil && s.cliSess.id != 0) || len(s.hostSessions) > 0
	s.mu.RUnlock()

	msg := protocol.ChatMessage{
		SessionID:  sessionID,
		RoomCode:   roomCode,
		SenderID:   myID,
		SenderName: senderName,
		Text:       text,
		IsAI:       isAI,
		TS:         time.Now().UnixMilli(),
	}

	if hasPeer {
		if err := s.sendWS(protocol.TypeChatMessage, msg); err != nil {
			return protocol.ChatMessage{}, fmt.Errorf("не удалось отправить сообщение: %w", err)
		}
	}

	stored := s.appendChatMessage(msg)
	return stored, nil
}

func (s *WarpLinkService) handleIncomingChat(msg protocol.ChatMessage) {
	if strings.TrimSpace(msg.Text) == "" {
		return
	}
	if msg.TS == 0 {
		msg.TS = time.Now().UnixMilli()
	}
	s.appendChatMessage(msg)
}

func (s *WarpLinkService) appendChatMessage(msg protocol.ChatMessage) protocol.ChatMessage {
	s.mu.Lock()
	s.chatSeq++
	msg.ID = s.chatSeq
	s.chatMessages = append(s.chatMessages, msg)
	if len(s.chatMessages) > maxChatHistory {
		s.chatMessages = s.chatMessages[len(s.chatMessages)-maxChatHistory:]
	}
	waiters := make([]chan protocol.ChatMessage, 0, len(s.chatWaiters))
	for ch := range s.chatWaiters {
		waiters = append(waiters, ch)
	}
	s.mu.Unlock()

	for _, ch := range waiters {
		select {
		case ch <- msg:
		default:
		}
	}
	s.emitEvent("app:chat", msg)
	return msg
}

func (s *WarpLinkService) filterChatMessages(afterID uint64, onlyPeer bool) []protocol.ChatMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	myID := s.cfg.DeviceID()
	var out []protocol.ChatMessage
	for _, m := range s.chatMessages {
		if m.ID <= afterID {
			continue
		}
		if onlyPeer && (m.SenderID == myID || m.IsAI) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// LocalBridgeHandler exposes a loopback-only HTTP API for real-time AI/automation chat
// integration (instant long-polling on /chat/wait + instant /chat/send over WarpLink WS).
func (s *WarpLinkService) LocalBridgeHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":      true,
			"version": AppVersion,
		})
	})

	mux.HandleFunc("/chat", func(w http.ResponseWriter, r *http.Request) {
		afterID, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		onlyPeer := r.URL.Query().Get("only_peer") == "1" || r.URL.Query().Get("only_peer") == "true"
		msgs := s.filterChatMessages(afterID, onlyPeer)
		if msgs == nil {
			msgs = []protocol.ChatMessage{}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"messages": msgs,
		})
	})

	mux.HandleFunc("/chat/wait", func(w http.ResponseWriter, r *http.Request) {
		afterID, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		onlyPeer := r.URL.Query().Get("only_peer") == "1" || r.URL.Query().Get("only_peer") == "true"
		timeoutSec, _ := strconv.Atoi(r.URL.Query().Get("timeout"))
		if timeoutSec <= 0 {
			timeoutSec = 30
		}
		if timeoutSec > 60 {
			timeoutSec = 60
		}

		// Subscribe before checking backlog to avoid missing a message in between.
		ch := make(chan protocol.ChatMessage, 8)
		s.mu.Lock()
		s.chatWaiters[ch] = struct{}{}
		myID := s.cfg.DeviceID()
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.chatWaiters, ch)
			s.mu.Unlock()
		}()

		if msgs := s.filterChatMessages(afterID, onlyPeer); len(msgs) > 0 {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(map[string]any{"messages": msgs})
			return
		}

		timer := time.NewTimer(time.Duration(timeoutSec) * time.Second)
		defer timer.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case <-s.ctx.Done():
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_ = json.NewEncoder(w).Encode(map[string]any{"messages": []protocol.ChatMessage{}})
				return
			case <-timer.C:
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_ = json.NewEncoder(w).Encode(map[string]any{"messages": []protocol.ChatMessage{}})
				return
			case msg := <-ch:
				if msg.ID <= afterID {
					continue
				}
				if onlyPeer && (msg.SenderID == myID || msg.IsAI) {
					continue
				}
				msgs := s.filterChatMessages(afterID, onlyPeer)
				if len(msgs) == 0 {
					msgs = []protocol.ChatMessage{msg}
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_ = json.NewEncoder(w).Encode(map[string]any{"messages": msgs})
				return
			}
		}
	})

	mux.HandleFunc("/chat/send", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Text   string `json:"text"`
			Sender string `json:"sender"`
			IsAI   bool   `json:"is_ai"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		if body.IsAI && strings.TrimSpace(body.Sender) == "" {
			body.Sender = "AI"
		}
		msg, err := s.SendChatMessageEx(body.Text, body.Sender, body.IsAI)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(msg)
	})

	mux.HandleFunc("/debug/net", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		type netSessionDebug struct {
			SessionID       uint32   `json:"session_id"`
			Name            string   `json:"name"`
			RouteMode       string   `json:"route_mode"`
			PeerAddr        string   `json:"peer_addr"`
			ViaRadmin       bool     `json:"via_radmin"`
			RTTMs           float64  `json:"rtt_ms"`
			LocalCandidates []string `json:"local_candidates"`
			PeerCandidates  []string `json:"peer_candidates"`
		}
		s.mu.RLock()
		hosts := make([]netSessionDebug, 0, len(s.hostSessions))
		for _, hs := range s.hostSessions {
			if hs.node == nil {
				continue
			}
			di := hs.node.DebugInfo()
			hosts = append(hosts, netSessionDebug{
				SessionID:       hs.id,
				Name:            hs.clientName,
				RouteMode:       string(di.Stats.RouteMode),
				PeerAddr:        di.Stats.PeerAddr,
				ViaRadmin:       di.Stats.ViaRadmin,
				RTTMs:           di.Stats.RTTMs,
				LocalCandidates: di.LocalCandidates,
				PeerCandidates:  di.PeerCandidates,
			})
		}
		var cli *netSessionDebug
		if s.cliSess != nil && s.cliSess.node != nil {
			di := s.cliSess.node.DebugInfo()
			cli = &netSessionDebug{
				SessionID:       s.cliSess.id,
				Name:            s.cliSess.hostName,
				RouteMode:       string(di.Stats.RouteMode),
				PeerAddr:        di.Stats.PeerAddr,
				ViaRadmin:       di.Stats.ViaRadmin,
				RTTMs:           di.Stats.RTTMs,
				LocalCandidates: di.LocalCandidates,
				PeerCandidates:  di.PeerCandidates,
			}
		}
		s.mu.RUnlock()

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"version":        AppVersion,
			"host_sessions":  hosts,
			"client_session": cli,
		})
	})

	return mux
}

func (s *WarpLinkService) startLocalBridge() {
	ln, err := net.Listen("tcp", LocalBridgeAddr)
	if err != nil {
		return // Another instance or port busy; non-fatal.
	}
	srv := &http.Server{
		Handler:           s.LocalBridgeHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.mu.Lock()
	s.bridgeHTTP = srv
	s.mu.Unlock()
	go func() {
		_ = srv.Serve(ln)
	}()
}

func (s *WarpLinkService) stopLocalBridge() {
	s.mu.Lock()
	srv := s.bridgeHTTP
	s.bridgeHTTP = nil
	s.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
}
