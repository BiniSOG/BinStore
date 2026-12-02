// Notification service: persists in-app notifications, pushes realtime
// messages to connected clients over WebSocket, and sends mobile push
// notifications through Firebase Cloud Messaging when configured.
package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/binisog/binstore/backend/pkg/app"
	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/config"
	"github.com/binisog/binstore/backend/pkg/events"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

//go:embed migrations/*.sql
var migrations embed.FS

type svc struct {
	*app.App
	hub *Hub
	fcm *FCM
}

func main() {
	a := app.New("notification-service", app.Options{Migrations: migrations, Bus: true})
	s := &svc{App: a, hub: NewHub(), fcm: NewFCM(a.Ctx)}
	app.Must(a.Bus.Subscribe(a.Ctx, "notification-notify", []string{events.SubjectNotify}, s.onNotify), "subscribe")
	// Every instance receives every realtime message and forwards it to its own sockets.
	_, err := a.Bus.SubscribeRT("rt.user.*", func(subject string, data []byte) {
		s.hub.Send(strings.TrimPrefix(subject, "rt.user."), data)
	})
	app.Must(err, "subscribe realtime")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", s.websocket)
	mux.HandleFunc("GET /notifications", auth.Require(s.list))
	mux.HandleFunc("GET /notifications/unread-count", auth.Require(s.unread))
	mux.HandleFunc("POST /notifications/read-all", auth.Require(s.readAll))
	mux.HandleFunc("POST /notifications/{id}/read", auth.Require(s.read))
	mux.HandleFunc("POST /devices", auth.Require(s.registerDevice))
	mux.HandleFunc("DELETE /devices/{token}", auth.Require(s.removeDevice))
	a.Serve(mux)
}

type Notification struct {
	ID        string         `json:"id"`
	Type      string         `json:"type"`
	Title     string         `json:"title"`
	Body      string         `json:"body"`
	Data      map[string]any `json:"data"`
	Alert     bool           `json:"alert"`
	ReadAt    *time.Time     `json:"read_at"`
	CreatedAt time.Time      `json:"created_at"`
}

func (s *svc) onNotify(ctx context.Context, e events.Event) error {
	var n events.Notification
	if err := e.Decode(&n); err != nil {
		return nil
	}
	if n.Data == nil {
		n.Data = map[string]any{}
	}
	data, _ := json.Marshal(n.Data)
	for _, uid := range n.UserIDs {
		if uid == "" {
			continue
		}
		var out Notification
		// Use the event id to make redelivery idempotent per user.
		err := s.DB.QueryRow(ctx, `INSERT INTO notifications(id, user_id, type, title, body, data)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO NOTHING RETURNING id, created_at`, uuid.NewSHA1(uuid.NameSpaceOID, []byte(e.ID+":"+uid)).String(), uid, n.Type, n.Title, n.Body, data).Scan(&out.ID, &out.CreatedAt)
		if err != nil {
			continue // already stored
		}
		out.Type, out.Title, out.Body, out.Data, out.Alert = n.Type, n.Title, n.Body, n.Data, n.Alert
		_ = s.Bus.PublishRT(events.RTUserSubject(uid), events.RTMessage{Type: "notification", Data: out})
		if s.fcm != nil {
			s.push(ctx, uid, out)
		}
	}
	return nil
}

func (s *svc) push(ctx context.Context, userID string, n Notification) {
	rows, err := s.DB.Query(ctx, `SELECT token FROM device_tokens WHERE user_id=$1`, userID)
	if err != nil {
		return
	}
	var tokens []string
	for rows.Next() {
		var t string
		if rows.Scan(&t) == nil {
			tokens = append(tokens, t)
		}
	}
	rows.Close()
	for _, t := range tokens {
		if gone := s.fcm.Send(ctx, t, n); gone {
			_, _ = s.DB.Exec(ctx, `DELETE FROM device_tokens WHERE token=$1`, t)
		}
	}
}

// --- REST ---

func (s *svc) list(w http.ResponseWriter, r *http.Request) error {
	p := httpx.Paginate(r, 30)
	rows, err := s.DB.Query(r.Context(), `SELECT id, type, title, body, data, read_at, created_at FROM notifications WHERE user_id=$1
		ORDER BY created_at DESC LIMIT $2 OFFSET $3`, auth.MustUser(r).UserID, p.Limit, p.Offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Type, &n.Title, &n.Body, &n.Data, &n.ReadAt, &n.CreatedAt); err != nil {
			return err
		}
		out = append(out, n)
	}
	return httpx.OK(w, out)
}

func (s *svc) unread(w http.ResponseWriter, r *http.Request) error {
	var n int
	if err := s.DB.QueryRow(r.Context(), `SELECT count(*) FROM notifications WHERE user_id=$1 AND read_at IS NULL`, auth.MustUser(r).UserID).Scan(&n); err != nil {
		return err
	}
	return httpx.OK(w, map[string]int{"unread": n})
}

func (s *svc) read(w http.ResponseWriter, r *http.Request) error {
	_, err := s.DB.Exec(r.Context(), `UPDATE notifications SET read_at=now() WHERE id=$1 AND user_id=$2 AND read_at IS NULL`, r.PathValue("id"), auth.MustUser(r).UserID)
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (s *svc) readAll(w http.ResponseWriter, r *http.Request) error {
	_, err := s.DB.Exec(r.Context(), `UPDATE notifications SET read_at=now() WHERE user_id=$1 AND read_at IS NULL`, auth.MustUser(r).UserID)
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (s *svc) registerDevice(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		return err
	}
	if req.Token == "" {
		return httpx.Validation(map[string]string{"token": "required"})
	}
	_, err := s.DB.Exec(r.Context(), `INSERT INTO device_tokens(token, user_id, platform) VALUES ($1,$2,$3)
		ON CONFLICT (token) DO UPDATE SET user_id=EXCLUDED.user_id, platform=EXCLUDED.platform`, req.Token, auth.MustUser(r).UserID, req.Platform)
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

func (s *svc) removeDevice(w http.ResponseWriter, r *http.Request) error {
	_, err := s.DB.Exec(r.Context(), `DELETE FROM device_tokens WHERE token=$1 AND user_id=$2`, r.PathValue("token"), auth.MustUser(r).UserID)
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}

// --- WebSocket hub ---

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	CheckOrigin:     func(*http.Request) bool { return true }, // token-authenticated; CORS enforced by gateway
}

type conn struct {
	ws   *websocket.Conn
	send chan []byte
}

// Hub tracks live connections per user.
type Hub struct {
	mu    sync.RWMutex
	conns map[string]map[*conn]struct{}
}

func NewHub() *Hub { return &Hub{conns: map[string]map[*conn]struct{}{}} }

func (h *Hub) add(uid string, c *conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[uid] == nil {
		h.conns[uid] = map[*conn]struct{}{}
	}
	h.conns[uid][c] = struct{}{}
}

func (h *Hub) remove(uid string, c *conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.conns[uid], c)
	if len(h.conns[uid]) == 0 {
		delete(h.conns, uid)
	}
}

// Send delivers a message to all of a user's connections without blocking.
func (h *Hub) Send(uid string, msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.conns[uid] {
		select {
		case c.send <- msg:
		default: // slow consumer; drop
		}
	}
}

func (s *svc) websocket(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("token")
	if tok == "" {
		tok = auth.BearerToken(r)
	}
	claims, err := auth.Parse(s.Cfg.JWTSecret, tok)
	if err != nil || claims.Scope != "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	uid := claims.Subject
	c := &conn{ws: ws, send: make(chan []byte, 64)}
	s.hub.add(uid, c)
	slog.Info("ws connected", "user", uid, "role", claims.Role)
	hello, _ := json.Marshal(events.RTMessage{Type: "hello", Data: map[string]string{"user_id": uid}})
	c.send <- hello

	done := make(chan struct{})
	go func() { // writer
		ping := time.NewTicker(25 * time.Second)
		defer ping.Stop()
		for {
			select {
			case msg := <-c.send:
				_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if ws.WriteMessage(websocket.TextMessage, msg) != nil {
					return
				}
			case <-ping.C:
				_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if ws.WriteMessage(websocket.PingMessage, nil) != nil {
					return
				}
			case <-done:
				return
			}
		}
	}()
	ws.SetReadLimit(4096)
	_ = ws.SetReadDeadline(time.Now().Add(60 * time.Second))
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(60 * time.Second)) })
	for { // reader (clients only send pings / acks)
		if _, _, err := ws.ReadMessage(); err != nil {
			break
		}
		_ = ws.SetReadDeadline(time.Now().Add(60 * time.Second))
	}
	close(done)
	s.hub.remove(uid, c)
	_ = ws.Close()
}

// --- Firebase Cloud Messaging (HTTP v1) ---

type FCM struct {
	project string
	client  *http.Client
}

// NewFCM returns nil unless FCM_CREDENTIALS_JSON (service account JSON) is set.
func NewFCM(ctx context.Context) *FCM {
	creds := config.Get("FCM_CREDENTIALS_JSON", "")
	if creds == "" {
		slog.Info("FCM push disabled (FCM_CREDENTIALS_JSON not set); realtime WebSocket delivery only")
		return nil
	}
	c, err := google.CredentialsFromJSON(ctx, []byte(creds), "https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		slog.Error("invalid FCM credentials", "err", err)
		return nil
	}
	return &FCM{project: c.ProjectID, client: oauth2.NewClient(ctx, c.TokenSource)}
}

// Send pushes one notification; it reports true when the token is no longer valid.
func (f *FCM) Send(ctx context.Context, token string, n Notification) bool {
	data := map[string]string{"type": n.Type, "notification_id": n.ID}
	for k, v := range n.Data {
		data[k] = fmt.Sprint(v)
	}
	body, _ := json.Marshal(map[string]any{"message": map[string]any{
		"token": token, "notification": map[string]string{"title": n.Title, "body": n.Body}, "data": data,
		"android": map[string]any{"priority": "high"},
	}})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://fcm.googleapis.com/v1/projects/"+f.project+"/messages:send", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := f.client.Do(req)
	if err != nil {
		slog.Warn("fcm send failed", "err", err)
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusNotFound
}
