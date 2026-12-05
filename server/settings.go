package main

// settings.go — app-wide switches (the same for every device).
//
//	GET   /api/settings   → {"light_alerts": true}
//	PATCH /api/settings   {"light_alerts": false}

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
)

// boolSetting reads one switch; missing or broken → def.
func boolSetting(ctx context.Context, s *server, key string, def bool) bool {
	var v bool
	if err := s.db.QueryRow(ctx, `SELECT value::boolean FROM settings WHERE key = $1`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

func (s *server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"light_alerts": boolSetting(r.Context(), s, "light_alerts", true),
	})
}

func (s *server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LightAlerts *bool `json:"light_alerts"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad JSON", http.StatusBadRequest)
		return
	}
	if req.LightAlerts != nil {
		_, err := s.db.Exec(r.Context(), `
			INSERT INTO settings (key, value) VALUES ('light_alerts', to_jsonb($1::boolean))
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, *req.LightAlerts)
		if err != nil {
			log.Printf("settings: %v", err)
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
	}
	s.handleGetSettings(w, r)
}
