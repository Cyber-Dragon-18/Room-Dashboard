package main

// lightalert.go — the desk lamp warns you before HIGH-priority deadlines.
//
//	2 h before   → warm amber
//	30 min before → red
//	done / deleted / passed → the lamp goes back to how it was
//
// If the lamp is off, the alert turns it on (and turns it off again afterwards).
// If you change the lamp by hand during an alert, we respect that: when the alert
// ends, nothing is restored.
//
// Runs once a minute from the notifier. New alerts never START during quiet hours,
// but an alert that's showing still ends (and restores the lamp) at any time.
// Which lamp: DEADLINE_LIGHT_ID in .env, or else the light with the lowest id.

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/Cyber-Dragon-18/room-dashboard/server/devices"
)

type alertLook struct {
	R, G, B    uint8
	Brightness int
}

var alertLooks = map[string]alertLook{
	"amber": {R: 255, G: 120, B: 0, Brightness: 70},
	"red":   {R: 255, G: 0, B: 0, Brightness: 100},
}

type lightAlerts struct {
	s        *server
	deviceID int64 // 0 = no light to use
}

func newLightAlerts(s *server) *lightAlerts {
	a := &lightAlerts{s: s}
	if v := os.Getenv("DEADLINE_LIGHT_ID"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if _, ok := s.lights[id]; err != nil || !ok {
			log.Printf("light alerts: DEADLINE_LIGHT_ID=%q is not a light, ignoring", v)
		} else {
			a.deviceID = id
		}
	}
	if a.deviceID == 0 {
		ids := make([]int64, 0, len(s.lights))
		for id := range s.lights {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		if len(ids) > 0 {
			a.deviceID = ids[0]
		}
	}
	if a.deviceID != 0 {
		log.Printf("light alerts: using device %d (%s)", a.deviceID, s.byID[a.deviceID].Name)
	}
	return a
}

type activeAlert struct {
	DeadlineID int64
	Stage      string
	Prev       devices.LightState
	Shown      alertLook
}

func (a *lightAlerts) load(ctx context.Context) *activeAlert {
	var al activeAlert
	var prev, shown []byte
	err := a.s.db.QueryRow(ctx, `
		SELECT deadline_id, stage, prev, shown FROM light_alerts WHERE device_id = $1`,
		a.deviceID).Scan(&al.DeadlineID, &al.Stage, &prev, &shown)
	if err != nil {
		return nil // no row = no alert showing
	}
	if json.Unmarshal(prev, &al.Prev) != nil || json.Unmarshal(shown, &al.Shown) != nil {
		return nil
	}
	return &al
}

func (a *lightAlerts) check(ctx context.Context, now time.Time, quiet bool) {
	if a.deviceID == 0 {
		return
	}
	light := a.s.lights[a.deviceID]
	active := a.load(ctx)

	// The most urgent high-priority deadline in the next 2 hours
	var dlID int64
	var due time.Time
	found := false
	if boolSetting(ctx, a.s, "light_alerts", true) {
		err := a.s.db.QueryRow(ctx, `
			SELECT id, due_at FROM deadlines
			WHERE done_at IS NULL AND priority = 'high'
			  AND due_at > now() AND due_at <= now() + interval '2 hours'
			ORDER BY due_at LIMIT 1`).Scan(&dlID, &due)
		found = err == nil
	}

	// Nothing to warn about → end the alert if one is showing
	if !found {
		if active != nil {
			a.restore(ctx, light, active)
		}
		return
	}

	stage := "amber"
	if due.Sub(now) <= 30*time.Minute {
		stage = "red"
	}
	if active != nil && active.DeadlineID == dlID && active.Stage == stage {
		return // already showing the right thing
	}
	if quiet {
		return // don't start or change alerts at night
	}

	// Remember the ORIGINAL state only once (a second deadline doesn't overwrite it)
	var prev devices.LightState
	if active != nil {
		prev = active.Prev
	} else {
		st, err := light.State()
		if err != nil {
			log.Printf("light alerts: read lamp: %v", err)
			return
		}
		prev = st
	}

	look := alertLooks[stage]
	if !a.apply(light, look, !prev.On && active == nil) {
		return
	}

	prevJSON, _ := json.Marshal(prev)
	shownJSON, _ := json.Marshal(look)
	_, err := a.s.db.Exec(ctx, `
		INSERT INTO light_alerts (device_id, deadline_id, stage, prev, shown)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (device_id) DO UPDATE
		SET deadline_id = EXCLUDED.deadline_id, stage = EXCLUDED.stage,
		    prev = EXCLUDED.prev, shown = EXCLUDED.shown`,
		a.deviceID, dlID, stage, prevJSON, shownJSON)
	if err != nil {
		log.Printf("light alerts: save: %v", err)
	}
	log.Printf("light alerts: deadline %d → %s", dlID, stage)
}

// apply sets the warning colour (turning the lamp on first if needed).
func (a *lightAlerts) apply(light devices.Light, look alertLook, turnOn bool) bool {
	if turnOn {
		if err := light.SetPower(true); err != nil {
			log.Printf("light alerts: power on: %v", err)
			return false
		}
		a.publish(map[string]any{"on": true})
	}
	if err := light.SetColor(look.R, look.G, look.B); err != nil {
		log.Printf("light alerts: colour: %v", err)
		return false
	}
	a.publish(map[string]any{
		"mode":  "colour",
		"color": map[string]int{"r": int(look.R), "g": int(look.G), "b": int(look.B)},
	})
	if err := light.SetBrightness(look.Brightness); err != nil {
		log.Printf("light alerts: brightness: %v", err)
	}
	a.publish(map[string]any{"brightness": look.Brightness})
	return true
}

// restore puts the lamp back — unless you changed it by hand during the alert.
func (a *lightAlerts) restore(ctx context.Context, light devices.Light, al *activeAlert) {
	defer a.s.db.Exec(ctx, `DELETE FROM light_alerts WHERE device_id = $1`, a.deviceID)

	cur, err := light.State()
	if err != nil {
		log.Printf("light alerts: read lamp: %v", err)
		return
	}
	if !stillShowing(cur, al.Shown) {
		log.Print("light alerts: lamp was changed by hand — not restoring")
		return
	}

	// Put back the colour/white and brightness first (the lamp is on right now),
	// then switch it off if it was off — so next time you turn it on it's how you left it.
	p := al.Prev
	if p.Mode == "white" {
		if light.SetWhite(p.Temp) == nil {
			a.publish(map[string]any{"mode": "white", "temp": p.Temp})
		}
	} else if light.SetColor(p.R, p.G, p.B) == nil {
		a.publish(map[string]any{
			"mode":  "colour",
			"color": map[string]int{"r": int(p.R), "g": int(p.G), "b": int(p.B)},
		})
	}
	if p.Brightness > 0 && light.SetBrightness(p.Brightness) == nil {
		a.publish(map[string]any{"brightness": p.Brightness})
	}
	if !p.On && light.SetPower(false) == nil {
		a.publish(map[string]any{"on": false})
	}
	log.Print("light alerts: alert ended, lamp restored")
}

// Is the lamp still showing our alert colour? (Tuya converts RGB↔HSV, so allow some slack.)
func stillShowing(cur devices.LightState, look alertLook) bool {
	if !cur.On || cur.Mode != "colour" {
		return false
	}
	near := func(a, b uint8) bool { d := int(a) - int(b); return d > -30 && d < 30 }
	return near(cur.R, look.R) && near(cur.G, look.G) && near(cur.B, look.B)
}

// publish tells every open screen about the change (same events as the HTTP handlers).
func (a *lightAlerts) publish(changes map[string]any) {
	a.s.hub.publish(event{Type: "device.updated", DeviceID: a.deviceID, Changes: changes})
}
