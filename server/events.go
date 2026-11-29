package main

// events.go — calendar events (things with a start and an end time).
//
//	GET    /api/events?from=YYYY-MM-DD&to=YYYY-MM-DD   events that OVERLAP those days
//	POST   /api/events      {"title", "starts_at", "ends_at"?, "all_day"?, "notes"?, "color"?}
//	PATCH  /api/events/{id} any of those fields
//	DELETE /api/events/{id}
//
// Times are full timestamps in JSON (RFC 3339), e.g. "2026-11-30T14:00:00Z"
// or "2026-11-30T14:00:00+00:00". They're stored as TIMESTAMPTZ (UTC inside).

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // build the time-zone database into the binary, so Europe/Lisbon always works

	"github.com/jackc/pgx/v5"
)

// Your time zone: "from 2026-11-30" means midnight in Lisbon, not in UTC.
var lisbon = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		return time.UTC
	}
	return loc
}()

type calendarEvent struct {
	ID       int64     `json:"id"`
	Title    string    `json:"title"`
	Notes    string    `json:"notes"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
	AllDay   bool      `json:"all_day"`
	Color    string    `json:"color"`
}

const eventColumns = `id, title, notes, starts_at, ends_at, all_day, color`

func scanEvent(row interface{ Scan(...any) error }) (calendarEvent, error) {
	var e calendarEvent
	err := row.Scan(&e.ID, &e.Title, &e.Notes, &e.StartsAt, &e.EndsAt, &e.AllDay, &e.Color)
	return e, err
}

// Colours are empty (default) or "#rrggbb"
var validColor = regexp.MustCompile(`^(#[0-9a-fA-F]{6})?$`)

// validateEvent checks the FINAL event (after a PATCH, the combination matters).
func validateEvent(e calendarEvent) error {
	if strings.TrimSpace(e.Title) == "" {
		return errors.New("title is required")
	}
	if e.EndsAt.Before(e.StartsAt) {
		return errors.New("ends_at can't be before starts_at")
	}
	if !validColor.MatchString(e.Color) {
		return errors.New(`color must be empty or like "#f2a65a"`)
	}
	return nil
}

// GET /api/events?from=YYYY-MM-DD&to=YYYY-MM-DD   (both days included)
func (s *server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	from, err1 := time.ParseInLocation("2006-01-02", r.URL.Query().Get("from"), lisbon)
	to, err2 := time.ParseInLocation("2006-01-02", r.URL.Query().Get("to"), lisbon)
	if err1 != nil || err2 != nil {
		http.Error(w, "from and to must be dates like 2026-11-25", http.StatusBadRequest)
		return
	}
	end := to.AddDate(0, 0, 1) // up to the END of the "to" day

	// Overlap: it starts before the range ends AND ends after the range starts.
	// So an event from Friday to Monday shows up when you look at the weekend.
	rows, err := s.db.Query(r.Context(), `
		SELECT `+eventColumns+` FROM events
		WHERE starts_at < $2 AND ends_at >= $1
		ORDER BY starts_at, id`, from, end)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	list := []calendarEvent{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		list = append(list, e)
	}
	writeJSON(w, http.StatusOK, list)
}

// POST /api/events
func (s *server) handleCreateEvent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title    string     `json:"title"`
		Notes    string     `json:"notes"`
		StartsAt *time.Time `json:"starts_at"`
		EndsAt   *time.Time `json:"ends_at"` // optional: defaults to 1 hour after the start
		AllDay   bool       `json:"all_day"`
		Color    string     `json:"color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON (times must look like 2026-11-30T14:00:00Z)", http.StatusBadRequest)
		return
	}
	if req.StartsAt == nil {
		http.Error(w, "starts_at is required", http.StatusBadRequest)
		return
	}

	e := calendarEvent{
		Title:    strings.TrimSpace(req.Title),
		Notes:    req.Notes,
		StartsAt: *req.StartsAt,
		EndsAt:   req.StartsAt.Add(time.Hour),
		AllDay:   req.AllDay,
		Color:    req.Color,
	}
	if req.EndsAt != nil {
		e.EndsAt = *req.EndsAt
	}
	if err := validateEvent(e); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	e, err := scanEvent(s.db.QueryRow(r.Context(), `
		INSERT INTO events (title, notes, starts_at, ends_at, all_day, color)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+eventColumns,
		e.Title, e.Notes, e.StartsAt, e.EndsAt, e.AllDay, e.Color))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.hub.publish(event{Type: "event.created", Event: &e})
	writeJSON(w, http.StatusCreated, e)
}

// PATCH /api/events/{id}   send only what changes
func (s *server) handleUpdateEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "event id must be a number", http.StatusBadRequest)
		return
	}

	var req struct {
		Title    *string    `json:"title"`
		Notes    *string    `json:"notes"`
		StartsAt *time.Time `json:"starts_at"`
		EndsAt   *time.Time `json:"ends_at"`
		AllDay   *bool      `json:"all_day"`
		Color    *string    `json:"color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON (times must look like 2026-11-30T14:00:00Z)", http.StatusBadRequest)
		return
	}

	// 1. Read the current event
	e, err := scanEvent(s.db.QueryRow(r.Context(),
		`SELECT `+eventColumns+` FROM events WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "event not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 2. Apply what was sent
	if req.Title != nil {
		e.Title = strings.TrimSpace(*req.Title)
	}
	if req.Notes != nil {
		e.Notes = *req.Notes
	}
	if req.StartsAt != nil {
		e.StartsAt = *req.StartsAt
	}
	if req.EndsAt != nil {
		e.EndsAt = *req.EndsAt
	}
	if req.AllDay != nil {
		e.AllDay = *req.AllDay
	}
	if req.Color != nil {
		e.Color = *req.Color
	}

	// 3. Validate the RESULT (e.g. a new start after the old end)
	if err := validateEvent(e); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// 4. Write it back
	e, err = scanEvent(s.db.QueryRow(r.Context(), `
		UPDATE events
		SET title = $2, notes = $3, starts_at = $4, ends_at = $5, all_day = $6, color = $7
		WHERE id = $1
		RETURNING `+eventColumns,
		e.ID, e.Title, e.Notes, e.StartsAt, e.EndsAt, e.AllDay, e.Color))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "event not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.hub.publish(event{Type: "event.updated", Event: &e})
	writeJSON(w, http.StatusOK, e)
}

// DELETE /api/events/{id}
func (s *server) handleDeleteEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "event id must be a number", http.StatusBadRequest)
		return
	}

	e, err := scanEvent(s.db.QueryRow(r.Context(),
		`DELETE FROM events WHERE id = $1 RETURNING `+eventColumns, id))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "event not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.hub.publish(event{Type: "event.deleted", Event: &e})
	w.WriteHeader(http.StatusNoContent)
}
