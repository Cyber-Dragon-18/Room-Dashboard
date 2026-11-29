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

type todo struct {
	ID       int64      `json:"id"`
	Title    string     `json:"title"`
	Notes    string     `json:"notes"`
	Day      *string    `json:"day"`
	DoneAt   *time.Time `json:"done_at"`
	Position int        `json:"position"`
}

const todoColumns = `id, title, notes, day::text, done_at, position`

func scanTodo(row interface{ Scan(...any) error }) (todo, error) {
	var t todo
	err := row.Scan(&t.ID, &t.Title, &t.Notes, &t.Day, &t.DoneAt, &t.Position)
	return t, err
}

func validDay(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// GET /api/todos?from=YYYY-MM-DD&to=YYYY-MM-DD

func (s *server) handleListTodos(w http.ResponseWriter, r *http.Request) {
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")

	if !validDay(from) || !validDay(to) {
		http.Error(w, "from and to must be dates like 2026-11-26", http.StatusBadRequest)
		return
	}

	rows, err := s.db.Query(r.Context(), `
		SELECT `+todoColumns+` FROM todos
		WHERE day BETWEEN $1 AND $2 OR day IS NULL
		ORDER BY day NULLS LAST, position, id`, from, to)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	list := []todo{}
	for rows.Next() {
		t, err := scanTodo(rows)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		list = append(list, t)
	}
	writeJSON(w, http.StatusOK, list)
}

// POST /api/todo

func (s *server) handleCreateTodo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string  `json:"title"`
		Notes string  `json:"notes"`
		Day   *string `json:"day"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalis JSON", http.StatusBadRequest)
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}
	if req.Day != nil && !validDay(*req.Day) {
		http.Error(w, "day must be a date like 2026-11-26", http.StatusBadRequest)
		return
	}

	t, err := scanTodo(s.db.QueryRow(r.Context(), `
		INSERT INTO todos (title, notes, day, position)
		VALUES ($1, $2, $3::date, COALESCE(
			(SELECT MAX(position) FROM todos WHERE day IS NOT DISTINCT FROM $3::date), 0) + 100)
		RETURNING `+todoColumns, req.Title, req.Notes, req.Day))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.hub.publish(event{Type: "todo.create", Todo: &t})
	writeJSON(w, http.StatusCreated, t)
}

// DELETE /api/todos/{id}

func (s *server) handleDeleteTodo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "todo id must be a number", http.StatusBadRequest)
		return
	}

	t, err := scanTodo(s.db.QueryRow(r.Context(),
		`DELETE FROM todos WHERE id = $1 RETURNING `+todoColumns, id))

	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "todo not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.hub.publish(event{Type: "todo.deleted", Todo: &t})
	w.WriteHeader(http.StatusNoContent)
}

// PATCH /api/todos/{id}

func (s *server) handleUpdateTodo(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "todo id must be a number", http.StatusBadRequest)
		return
	}

	var req struct {
		Title    *string `json:"title"`
		Notes    *string `json:"notes"`
		Day      *string `json:"day"`
		Someday  bool    `json:"someday"`
		Done     *bool   `json:"done"`
		Position *int    `json:"position"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	// 1. Read the current to-do
	t, err := scanTodo(s.db.QueryRow(r.Context(),
		`SELECT `+todoColumns+` FROM todos WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		http.Error(w, "todo not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// 2. Apply only the fields that were sent (validating each one)
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" {
			http.Error(w, "title can't be empty", http.StatusBadRequest)
			return
		}
		t.Title = title
	}
	if req.Notes != nil {
		t.Notes = *req.Notes
	}
	if req.Someday {
		t.Day = nil
	} else if req.Day != nil {
		if !validDay(*req.Day) {
			http.Error(w, "day must be a date like 2026-11-25", http.StatusBadRequest)
			return
		}
		t.Day = req.Day
	}
	if req.Done != nil {
		switch {
		case *req.Done && t.DoneAt == nil: // tick: remember when
			now := time.Now()
			t.DoneAt = &now
		case !*req.Done: // untick
			t.DoneAt = nil
		} // already done + "done": true → keep the original time
	}
	if req.Position != nil {
		t.Position = *req.Position
	}

	// 3. Write the whole (changed) to-do back
	t, err = scanTodo(s.db.QueryRow(r.Context(), `
		UPDATE todos
		SET title = $2, notes = $3, day = $4::date, done_at = $5, position = $6
		WHERE id = $1
		RETURNING `+todoColumns,
		t.ID, t.Title, t.Notes, t.Day, t.DoneAt, t.Position))
	if errors.Is(err, pgx.ErrNoRows) { // deleted by someone else in the meantime
		http.Error(w, "todo not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.hub.publish(event{Type: "todo.updated", Todo: &t})
	writeJSON(w, http.StatusOK, t)
}
