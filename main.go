package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const appShell = `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <meta name="theme-color" content="#111511">
    <meta name="description" content="A face, a voice, a moment. Meet someone new on Unknowns.">
    <title>Unknowns — faces, not profiles</title>
    <link rel="stylesheet" href="/assets/app.css">
    <script defer src="/assets/app.iife.js"></script>
  </head>
  <body>
    <div id="app">
      <main class="boot-screen" aria-live="polite">
        <span class="boot-mark">✳</span>
        <h1>Unknowns</h1>
        <p>Getting your little corner ready…</p>
        <noscript><p>JavaScript must be enabled to use video chat.</p></noscript>
      </main>
    </div>
  </body>
</html>`

const maxSignalBytes = 16 * 1024

type signalMessage struct {
	Type      string          `json:"type"`
	PeerID    string          `json:"peerId,omitempty"`
	Initiator bool            `json:"initiator,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

type chatSession struct {
	id      string
	partner string
	queued  bool
	conn    *websocket.Conn
	out     chan signalMessage
}

type hub struct {
	mu       sync.Mutex
	sessions map[string]*chatSession
	waiting  []string
}

func newHub() *hub {
	return &hub{sessions: make(map[string]*chatSession)}
}

func (h *hub) createSession() (string, error) {
	randomID := make([]byte, 16)
	if _, err := rand.Read(randomID); err != nil {
		return "", fmt.Errorf("create session ID: %w", err)
	}

	id := hex.EncodeToString(randomID)
	h.mu.Lock()
	h.sessions[id] = &chatSession{id: id, out: make(chan signalMessage, 32)}
	h.mu.Unlock()
	return id, nil
}

func (h *hub) match(id string) (bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	session := h.sessions[id]
	if session == nil {
		return false, errors.New("session not found")
	}
	if session.conn == nil {
		return false, errors.New("signaling connection is not ready")
	}
	if session.partner != "" {
		return true, nil
	}
	if session.queued {
		return false, nil
	}

	session.queued = true
	for len(h.waiting) > 0 {
		candidateID := h.waiting[0]
		h.waiting = h.waiting[1:]
		candidate := h.sessions[candidateID]
		if candidate == nil || !candidate.queued || candidate.partner != "" || candidate.conn == nil || candidateID == id {
			continue
		}

		session.queued = false
		candidate.queued = false
		session.partner = candidate.id
		candidate.partner = session.id
		if !h.publish(session, signalMessage{Type: "matched", PeerID: candidate.id, Initiator: true}) ||
			!h.publish(candidate, signalMessage{Type: "matched", PeerID: session.id}) {
			h.endChat(session)
			return false, errors.New("could not notify matched guests")
		}
		return true, nil
	}

	h.waiting = append(h.waiting, id)
	return false, nil
}

func (h *hub) relay(id string, message signalMessage) error {
	if message.Type != "offer" && message.Type != "answer" && message.Type != "candidate" {
		return errors.New("unsupported signaling message")
	}
	if len(message.Payload) == 0 || len(message.Payload) > maxSignalBytes || !json.Valid(message.Payload) {
		return errors.New("invalid signaling payload")
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	session := h.sessions[id]
	if session == nil {
		return errors.New("session not found")
	}
	partner := h.sessions[session.partner]
	if partner == nil {
		return errors.New("not connected to a stranger")
	}
	if !h.publish(partner, signalMessage{Type: message.Type, Payload: message.Payload}) {
		return errors.New("stranger's signaling queue is full")
	}
	return nil
}

func (h *hub) skip(id string) (bool, error) {
	h.mu.Lock()
	session := h.sessions[id]
	if session == nil {
		h.mu.Unlock()
		return false, errors.New("session not found")
	}
	h.endChat(session)
	session.queued = false
	h.mu.Unlock()
	return h.match(id)
}

func (h *hub) stop(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if session := h.sessions[id]; session != nil {
		h.endChat(session)
	}
}

func (h *hub) endChat(session *chatSession) {
	if session.partner != "" {
		partner := h.sessions[session.partner]
		if partner != nil {
			partner.partner = ""
			h.publish(partner, signalMessage{Type: "ended"})
		}
		session.partner = ""
	}
	session.queued = false
}

func (h *hub) leave(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	session := h.sessions[id]
	if session == nil {
		return
	}
	h.endChat(session)
	delete(h.sessions, id)
	close(session.out)
}

func (h *hub) publish(session *chatSession, message signalMessage) bool {
	select {
	case session.out <- message:
		return true
	default:
		log.Printf("signaling queue full for session %s", session.id)
		return false
	}
}

type server struct {
	hub      *hub
	upgrader websocket.Upgrader
}

func newServer() *server {
	return &server{
		hub: newHub(),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			CheckOrigin:     sameOrigin,
		},
	}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.index)
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", http.FileServer(http.Dir("web/dist"))))
	mux.HandleFunc("GET /api/guests", s.guests)
	mux.HandleFunc("POST /api/session", s.createSession)
	mux.HandleFunc("GET /ws/{id}", s.signaling)
	return securityHeaders(mux)
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	return strings.EqualFold(strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://"), r.Host)
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := fmt.Fprint(w, appShell); err != nil {
		log.Printf("write app shell: %v", err)
	}
}

func (s *server) guests(w http.ResponseWriter, _ *http.Request) {
	s.hub.mu.Lock()
	count := len(s.hub.sessions)
	s.hub.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]int{"guests": count})
}

func (s *server) createSession(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "A same-origin request is required", http.StatusForbidden)
		return
	}
	id, err := s.hub.createSession()
	if err != nil {
		http.Error(w, "Could not start a video session", http.StatusInternalServerError)
		log.Printf("create session: %v", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (s *server) signaling(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.hub.mu.Lock()
	session := s.hub.sessions[id]
	if session == nil || session.conn != nil {
		s.hub.mu.Unlock()
		http.Error(w, "Video session not found or already connected", http.StatusNotFound)
		return
	}
	s.hub.mu.Unlock()

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("upgrade signaling connection: %v", err)
		return
	}

	s.hub.mu.Lock()
	session = s.hub.sessions[id]
	if session == nil || session.conn != nil {
		s.hub.mu.Unlock()
		_ = conn.Close()
		return
	}
	session.conn = conn
	s.hub.mu.Unlock()

	defer func() {
		s.hub.leave(id)
		_ = conn.Close()
	}()

	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		s.writeSignals(conn, session.out)
	}()

	conn.SetReadLimit(maxSignalBytes)
	_ = conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	})
	for {
		var message signalMessage
		if err := conn.ReadJSON(&message); err != nil {
			break
		}
		switch message.Type {
		case "find":
			if _, err := s.hub.match(id); err != nil {
				log.Printf("match session %s: %v", id, err)
			}
		case "skip":
			if _, err := s.hub.skip(id); err != nil {
				log.Printf("skip session %s: %v", id, err)
			}
		case "stop":
			s.hub.stop(id)
		case "offer", "answer", "candidate":
			if err := s.hub.relay(id, message); err != nil {
				log.Printf("relay %s for session %s: %v", message.Type, id, err)
			}
		default:
			_ = conn.WriteControl(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "unsupported signaling message"),
				time.Now().Add(time.Second))
			return
		}
	}
	_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
	_ = conn.Close()
	<-writerDone
}

func (s *server) writeSignals(conn *websocket.Conn, out <-chan signalMessage) {
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case message, open := <-out:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !open {
				_ = conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := conn.WriteJSON(message); err != nil {
				return
			}
		case <-ticker.C:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com; connect-src 'self' ws: wss:; img-src 'self' data: blob:; media-src 'self' blob:; base-uri 'none'")
		next.ServeHTTP(w, r)
	})
}

func main() {
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	address := ":" + port
	httpServer := &http.Server{
		Addr:              address,
		Handler:           newServer().routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Unknowns is ready at http://localhost%s", address)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
