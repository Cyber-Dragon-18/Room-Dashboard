package main

// push.go — Web Push: notifications that reach the phone/tablet even when the app is closed.
//
//	GET  /api/push/key          the server's public VAPID key (the browser needs it to subscribe)
//	POST /api/push/subscribe    {endpoint, keys: {p256dh, auth}, prefs}  save/update this browser
//	POST /api/push/unsubscribe  {endpoint}
//	POST /api/push/test         {endpoint}  send a test notification to that browser only
//
// How Web Push works, in short:
//  1. The browser asks ITS push service (Google for Chrome, Mozilla for Firefox…) for an
//     "endpoint" URL, and gives us that URL + two keys.
//  2. To notify, we POST an encrypted message to the endpoint, signed with our VAPID key
//     (so the push service knows it's really us). The library does the crypto.
//  3. The push service wakes the browser, which runs the "push" handler in service-worker.ts.
//
// Needs in .env (generate once with: go run . vapid):
//   VAPID_PUBLIC_KEY=...  VAPID_PRIVATE_KEY=...  VAPID_SUBJECT=mailto:you@example.com

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pusher struct {
	db      *pgxpool.Pool
	public  string
	private string
	subject string
}

func newPusher(db *pgxpool.Pool) *pusher {
	p := &pusher{
		db:      db,
		public:  os.Getenv("VAPID_PUBLIC_KEY"),
		private: os.Getenv("VAPID_PRIVATE_KEY"),
		subject: os.Getenv("VAPID_SUBJECT"),
	}
	if p.subject == "" {
		p.subject = "mailto:room-dashboard@example.com"
	}
	if !p.enabled() {
		log.Print("push: VAPID keys not set — notifications are off (run: go run . vapid)")
	}
	return p
}

func (p *pusher) enabled() bool { return p.public != "" && p.private != "" }

// notification is what the service worker receives (see the "push" handler there).
type notification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"` // page to open when tapped
	Tag   string `json:"tag,omitempty"` // same tag = replaces the previous one instead of stacking
}

type pushPrefs struct {
	Deadlines bool `json:"deadlines"`
	Events    bool `json:"events"`
	Morning   bool `json:"morning"`
}

type pushSub struct {
	ID       int64
	Endpoint string
	P256dh   string
	Auth     string
}

// sendToKind sends n to every browser whose prefs allow this kind
// ("deadlines", "events", "morning"). Returns how many got it.
func (p *pusher) sendToKind(ctx context.Context, kind string, n notification, urgency webpush.Urgency) int {
	if !p.enabled() {
		return 0
	}
	rows, err := p.db.Query(ctx, `
		SELECT id, endpoint, p256dh, auth FROM push_subscriptions
		WHERE (prefs->>$1)::boolean IS NOT FALSE`, kind)
	if err != nil {
		log.Printf("push: list subscriptions: %v", err)
		return 0
	}
	var subs []pushSub
	for rows.Next() {
		var s pushSub
		if err := rows.Scan(&s.ID, &s.Endpoint, &s.P256dh, &s.Auth); err != nil {
			log.Printf("push: scan: %v", err)
			continue
		}
		subs = append(subs, s)
	}
	rows.Close()

	sent := 0
	for _, s := range subs {
		if p.send(ctx, s, n, urgency) {
			sent++
		}
	}
	return sent
}

// send delivers one notification to one browser. Dead subscriptions are deleted.
func (p *pusher) send(ctx context.Context, s pushSub, n notification, urgency webpush.Urgency) bool {
	payload, _ := json.Marshal(n)
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: s.Endpoint,
		Keys:     webpush.Keys{P256dh: s.P256dh, Auth: s.Auth},
	}, &webpush.Options{
		Subscriber:      p.subject,
		VAPIDPublicKey:  p.public,
		VAPIDPrivateKey: p.private,
		TTL:             60 * 60, // if the device is offline, the push service keeps it 1 h
		Urgency:         urgency,
	})
	if err != nil {
		log.Printf("push: send to %d: %v", s.ID, err)
		return false
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		// The browser unsubscribed or the app was uninstalled → forget it
		log.Printf("push: subscription %d is gone, removing it", s.ID)
		p.db.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = $1`, s.ID)
		return false
	case resp.StatusCode >= 400:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		log.Printf("push: send to %d: %s %s", s.ID, resp.Status, body)
		return false
	}
	return true
}

// ---- HTTP handlers ----

// GET /api/push/key
func (s *server) handlePushKey(w http.ResponseWriter, r *http.Request) {
	if !s.push.enabled() {
		http.Error(w, "notifications are not configured on the server (VAPID keys missing)", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": s.push.public})
}

type subscribeRequest struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Prefs *pushPrefs `json:"prefs"`
}

// POST /api/push/subscribe — same endpoint again = update its keys/prefs
func (s *server) handlePushSubscribe(w http.ResponseWriter, r *http.Request) {
	var req subscribeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad JSON", http.StatusBadRequest)
		return
	}
	if req.Endpoint == "" || req.Keys.P256dh == "" || req.Keys.Auth == "" {
		http.Error(w, "endpoint and keys are required", http.StatusBadRequest)
		return
	}
	prefs := pushPrefs{Deadlines: true, Events: true, Morning: true}
	if req.Prefs != nil {
		prefs = *req.Prefs
	}
	prefsJSON, _ := json.Marshal(prefs)

	_, err := s.db.Exec(r.Context(), `
		INSERT INTO push_subscriptions (endpoint, p256dh, auth, device, prefs)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (endpoint) DO UPDATE
		SET p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth,
		    device = EXCLUDED.device, prefs = EXCLUDED.prefs`,
		req.Endpoint, req.Keys.P256dh, req.Keys.Auth, tokenName(r), prefsJSON)
	if err != nil {
		log.Printf("push subscribe: %v", err)
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/push/unsubscribe
func (s *server) handlePushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Endpoint == "" {
		http.Error(w, "endpoint is required", http.StatusBadRequest)
		return
	}
	if _, err := s.db.Exec(r.Context(), `DELETE FROM push_subscriptions WHERE endpoint = $1`, req.Endpoint); err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/push/test — only to the browser that asked
func (s *server) handlePushTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Endpoint == "" {
		http.Error(w, "endpoint is required", http.StatusBadRequest)
		return
	}
	var sub pushSub
	err := s.db.QueryRow(r.Context(), `
		SELECT id, endpoint, p256dh, auth FROM push_subscriptions WHERE endpoint = $1`,
		req.Endpoint).Scan(&sub.ID, &sub.Endpoint, &sub.P256dh, &sub.Auth)
	if err != nil {
		http.Error(w, "this browser is not subscribed", http.StatusNotFound)
		return
	}
	ok := s.push.send(r.Context(), sub, notification{
		Title: "Room Dashboard",
		Body:  "Notifications work on this device ✓",
		URL:   "/settings",
		Tag:   "test",
	}, webpush.UrgencyNormal)
	if !ok {
		http.Error(w, "the push service refused it (see server logs)", http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// "go run . vapid" — prints a fresh key pair for .env
func printVAPIDKeys() error {
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return err
	}
	fmt.Println("# Add these to .env (keep the private one secret, generate them ONCE):")
	fmt.Println("VAPID_PUBLIC_KEY=" + public)
	fmt.Println("VAPID_PRIVATE_KEY=" + private)
	fmt.Println("VAPID_SUBJECT=mailto:you@example.com")
	return nil
}
