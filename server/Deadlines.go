package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type deadline struct {
	ID       int64      `json:"id"`
	Title    string     `json:"title"`
	Notes    string     `json:"notes"`
	DueAt    time.Time  `json:"due_at"`
	Priority string     `json:"priority"` // "low" | "medium" | "high"
	DoneAt   *time.Time `json:"done_at"`  // null = not done
}

const deadlineColumns = `id, title, notes, due_at, priority, done_at`

func scanDeadline(row interface{ Scan(...any) error }) (deadline, error) {
	var d deadline
	err := row.Scan(&d.ID, &d.Title, &d.Notes, &d.DueAt, &d.Priority, &d.DoneAt)
	return d, err
}

func validateDeadline(d deadline) error {
	if strings.TrimSpace(d.Title) == "" {
		return errors.New("title is required")
	}
	switch d.Priority {
	case "low", "medium", "high":
		return nil
	}
	return errors.New(`priority must be "low", "medium" or "high"`)
}

// GET /api/deadlines
func (s *server) handleListDeadlines(w http.ResponseWriter, r *http.Request) {
	// Not done ones first (soonest first), then the recently done ones
	rows, err := s.db.Query(r.Context(), `
		SELECT `+deadlineColumns+` FROM deadlines
		WHERE done_at IS NULL OR done_at > now() - interval '7 days'
		ORDER BY done_at IS NOT NULL, due_at, id`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	list := []deadline{}
	for rows.Next() {
		d, err := scanDeadline(rows)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		list = append(list, d)
	}
	writeJSON(w, http.StatusOK, list)
}

// POST /api/deadlines
func (s *server) handleCreateDeadline(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title    string     `json:"title"`
		Notes    string     `json:"notes"`
		DueAt    *time.Time `json:"due_at"`
		Priority string     `json:"priority"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON (due_at must look like 2026-12-05T23:59:00Z)", http.StatusBadRequest)
		return
	}
	if req.DueAt == nil {
		http.Error(w, "due_at is required", http.StatusBadRequest)
		return
	}

	d := deadline{
		Title:    strings.TrimSpace(req.Title),
		Notes:    req.Notes,
		DueAt:    *req.DueAt,
		Priority: req.Priority,
	}
	if d.Priority == "" {
		d.Priority = "medium"
	}
	if err := validateDeadline(d); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	d, err := scanDeadline(s.db.QueryRow(r.Context(), `
		INSERT INTO deadlines (title, notes, due_at, priority)
		VALUES ($1, $2, $3, $4)
		RETURNING `+deadlineColumns,
		d.Title, d.Notes, d.DueAt, d.Priority))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.hub.publish(event{Type: "deadline.created", Deadline: &d})
	writeJSON(w, http.StatusCreated, d)
}

// PATCH /api/deadlines/{id}
func (s *server) handleUpdateDeadline(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "deadline id must be a number", http.StatusBadRequest)
		return
	}

	var req struct {
		Title    *string    `json:"title"`
		Notes    *string    `json:"notes"`
		DueAt    *time.Time `json:"due_at"`
		Priority *string    `json:"priority"`
		Done     *bool      `json:"done"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON (due_at must look like 2026-12-05T23:59:00Z)", http.StatusBadRequest)
		return
	}

	// 1. Read
	d, err := scanDeadline(s.db.QueryRow(r.Context(),
		`SELECT `+deadlineColumns+` FROM deadlines WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "deadline not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 2. Apply
	if req.Title != nil {
		d.Title = strings.TrimSpace(*req.Title)
	}
	if req.Notes != nil {
		d.Notes = *req.Notes
	}
	if req.DueAt != nil {
		d.DueAt = *req.DueAt
	}
	if req.Priority != nil {
		d.Priority = *req.Priority
	}
	if req.Done != nil {
		switch {
		case *req.Done && d.DoneAt == nil:
			now := time.Now()
			d.DoneAt = &now
		case !*req.Done:
			d.DoneAt = nil
		}
	}

	// 3. Validate the result
	if err := validateDeadline(d); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// 4. Write back
	d, err = scanDeadline(s.db.QueryRow(r.Context(), `
		UPDATE deadlines
		SET title = $2, notes = $3, due_at = $4, priority = $5, done_at = $6
		WHERE id = $1
		RETURNING `+deadlineColumns,
		d.ID, d.Title, d.Notes, d.DueAt, d.Priority, d.DoneAt))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "deadline not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.hub.publish(event{Type: "deadline.updated", Deadline: &d})
	writeJSON(w, http.StatusOK, d)
}

// DELETE /api/deadlines/{id}
func (s *server) handleDeleteDeadline(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "deadline id must be a number", http.StatusBadRequest)
		return
	}

	d, err := scanDeadline(s.db.QueryRow(r.Context(),
		`DELETE FROM deadlines WHERE id = $1 RETURNING `+deadlineColumns, id))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "deadline not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.hub.publish(event{Type: "deadline.deleted", Deadline: &d})
	w.WriteHeader(http.StatusNoContent)
}
