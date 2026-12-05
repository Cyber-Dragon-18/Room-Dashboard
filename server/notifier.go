package main

// notifier.go — the scheduler: once a minute, look at deadlines, events and the
// time of day, and send the notifications that are due.
//
//	Deadlines: 24 h before and 1 h before (only the most urgent one if both are due)
//	Events:    15 min before (not for all-day events)
//	Morning:   a summary of the day at NOTIFY_MORNING (default 08:00)
//	Lamp:      deadline light alerts (lightalert.go)
//
// Nothing is sent during quiet hours (NOTIFY_QUIET, default 23:00-08:00); a reminder
// whose moment falls inside them is skipped, not delayed.
//
// Every sent reminder is written to notifications_sent BEFORE sending, so it's never
// sent twice — even after a restart. The "stage" includes the due time, so if you move
// a deadline, its reminders come again for the new time.

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

type notifier struct {
	push    *pusher
	alerts  *lightAlerts
	quiet   [2]int // minutes since midnight: start, end
	morning int    // minutes since midnight
}

func newNotifier(s *server) *notifier {
	n := &notifier{push: s.push, alerts: newLightAlerts(s)}
	n.quiet = parseRange(envOr("NOTIFY_QUIET", "23:00-08:00"))
	n.morning = parseClock(envOr("NOTIFY_MORNING", "08:00"))
	return n
}

// run blocks forever; start it with: go n.run(ctx)
func (n *notifier) run(ctx context.Context) {
	log.Printf("notifier: running (checks every minute, push %v)", n.push.enabled())
	time.Sleep(10 * time.Second) // let the server finish starting
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		n.check(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (n *notifier) check(ctx context.Context) {
	now := time.Now().In(lisbon)
	quiet := n.isQuiet(now)

	// The lamp first: an alert that's showing must still end during quiet hours
	n.alerts.check(ctx, now, quiet)

	if quiet || !n.push.enabled() {
		return
	}
	n.checkDeadlines(ctx, now)
	n.checkEvents(ctx, now)
	n.checkMorning(ctx, now)

	// Once a day, forget reminders older than 30 days
	if now.Hour() == 4 && now.Minute() == 0 {
		n.push.db.Exec(ctx, `DELETE FROM notifications_sent WHERE sent_at < now() - interval '30 days'`)
	}
}

// claim records that a reminder is being sent. False = it was already sent.
func (n *notifier) claim(ctx context.Context, kind string, ref int64, stage string) bool {
	tag, err := n.push.db.Exec(ctx, `
		INSERT INTO notifications_sent (kind, ref_id, stage) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, kind, ref, stage)
	if err != nil {
		log.Printf("notifier: claim: %v", err)
		return false
	}
	return tag.RowsAffected() == 1
}

func (n *notifier) checkDeadlines(ctx context.Context, now time.Time) {
	rows, err := n.push.db.Query(ctx, `
		SELECT id, title, due_at, priority FROM deadlines
		WHERE done_at IS NULL AND due_at > now() AND due_at <= now() + interval '24 hours'`)
	if err != nil {
		log.Printf("notifier: deadlines: %v", err)
		return
	}
	type row struct {
		id       int64
		title    string
		due      time.Time
		priority string
	}
	var due []row
	for rows.Next() {
		var d row
		if err := rows.Scan(&d.id, &d.title, &d.due, &d.priority); err == nil {
			due = append(due, d)
		}
	}
	rows.Close()

	for _, d := range due {
		left := d.due.Sub(now)
		stage := "24h"
		if left <= time.Hour {
			stage = "1h"
		}
		key := fmt.Sprintf("%s@%d", stage, d.due.Unix())
		if !n.claim(ctx, "deadline", d.id, key) {
			continue
		}
		if stage == "1h" {
			// The 1 h one replaces the 24 h one, so mark that as done too
			n.claim(ctx, "deadline", d.id, fmt.Sprintf("24h@%d", d.due.Unix()))
		}

		urgency := webpush.UrgencyNormal
		if d.priority == "high" || stage == "1h" {
			urgency = webpush.UrgencyHigh
		}
		n.push.sendToKind(ctx, "deadlines", notification{
			Title: fmt.Sprintf("⚑ Deadline %s", inDuration(left)),
			Body:  fmt.Sprintf("%s — due %s", d.title, dayAndTime(d.due.In(lisbon), now)),
			URL:   "/planner",
			Tag:   fmt.Sprintf("deadline-%d", d.id), // the 1 h one replaces the 24 h one on screen
		}, urgency)
	}
}

func (n *notifier) checkEvents(ctx context.Context, now time.Time) {
	rows, err := n.push.db.Query(ctx, `
		SELECT id, title, starts_at FROM events
		WHERE NOT all_day AND starts_at > now() AND starts_at <= now() + interval '15 minutes'`)
	if err != nil {
		log.Printf("notifier: events: %v", err)
		return
	}
	type row struct {
		id     int64
		title  string
		starts time.Time
	}
	var soon []row
	for rows.Next() {
		var e row
		if err := rows.Scan(&e.id, &e.title, &e.starts); err == nil {
			soon = append(soon, e)
		}
	}
	rows.Close()

	for _, e := range soon {
		if !n.claim(ctx, "event", e.id, fmt.Sprintf("15m@%d", e.starts.Unix())) {
			continue
		}
		n.push.sendToKind(ctx, "events", notification{
			Title: fmt.Sprintf("%s %s", e.title, inDuration(e.starts.Sub(now))),
			Body:  "Starts at " + e.starts.In(lisbon).Format("15:04"),
			URL:   "/",
			Tag:   fmt.Sprintf("event-%d", e.id),
		}, webpush.UrgencyHigh)
	}
}

func (n *notifier) checkMorning(ctx context.Context, now time.Time) {
	mins := now.Hour()*60 + now.Minute()
	// A 30-minute window, so a restart at 08:05 still sends it (claim stops duplicates)
	if mins < n.morning || mins >= n.morning+30 {
		return
	}
	today := now.Format("2006-01-02")
	if !n.claim(ctx, "morning", 0, today) {
		return
	}

	db := n.push.db
	var todos, events int
	db.QueryRow(ctx, `SELECT count(*) FROM todos WHERE day = $1 AND done_at IS NULL`, today).Scan(&todos)

	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, lisbon)
	var firstTitle string
	var firstAt *time.Time
	db.QueryRow(ctx, `SELECT count(*) FROM events WHERE starts_at < $2 AND ends_at >= $1`,
		start, start.AddDate(0, 0, 1)).Scan(&events)
	db.QueryRow(ctx, `
		SELECT title, starts_at FROM events
		WHERE NOT all_day AND starts_at >= $1 AND starts_at < $2
		ORDER BY starts_at LIMIT 1`, now, start.AddDate(0, 0, 1)).Scan(&firstTitle, &firstAt)

	var nextTitle string
	var nextDue *time.Time
	db.QueryRow(ctx, `
		SELECT title, due_at FROM deadlines
		WHERE done_at IS NULL AND due_at > now()
		ORDER BY due_at LIMIT 1`).Scan(&nextTitle, &nextDue)

	var parts []string
	if todos > 0 {
		parts = append(parts, plural(todos, "to-do", "to-dos"))
	}
	if events > 0 {
		s := plural(events, "event", "events")
		if firstAt != nil {
			s += fmt.Sprintf(" (first: %s at %s)", firstTitle, firstAt.In(lisbon).Format("15:04"))
		}
		parts = append(parts, s)
	}
	if nextDue != nil {
		parts = append(parts, fmt.Sprintf("next deadline: %s, %s", nextTitle, dayAndTime(nextDue.In(lisbon), now)))
	}
	if len(parts) == 0 {
		return // nothing planned: no need to wake anyone up
	}

	n.push.sendToKind(ctx, "morning", notification{
		Title: "Good morning ☀ " + now.Format("Monday 2 January"),
		Body:  strings.Join(parts, " · "),
		URL:   "/",
		Tag:   "morning",
	}, webpush.UrgencyNormal)
}

// ---- small helpers ----

func (n *notifier) isQuiet(t time.Time) bool {
	m := t.Hour()*60 + t.Minute()
	s, e := n.quiet[0], n.quiet[1]
	if s == e {
		return false // "00:00-00:00" = no quiet hours
	}
	if s < e {
		return m >= s && m < e
	}
	return m >= s || m < e // crosses midnight
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// "08:30" → 510. Bad input → 0.
func parseClock(s string) int {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		log.Printf("notifier: bad time %q, using 00:00", s)
		return 0
	}
	return t.Hour()*60 + t.Minute()
}

// "23:00-08:00" → [1380, 480]
func parseRange(s string) [2]int {
	a, b, ok := strings.Cut(s, "-")
	if !ok {
		return [2]int{}
	}
	return [2]int{parseClock(a), parseClock(b)}
}

// "in 45 min", "in 3 h", "in 23 h"
func inDuration(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	if m < 60 {
		return fmt.Sprintf("in %d min", m)
	}
	return fmt.Sprintf("in %d h", int(d.Round(time.Hour).Hours()))
}

// "today 23:59", "tomorrow 09:00", "Fri 12 Dec 18:00"
func dayAndTime(t, now time.Time) string {
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	tomorrow := now.AddDate(0, 0, 1)
	y3, m3, d3 := tomorrow.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return "today " + t.Format("15:04")
	case y1 == y3 && m1 == m3 && d1 == d3:
		return "tomorrow " + t.Format("15:04")
	default:
		return t.Format("Mon 2 Jan 15:04")
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
