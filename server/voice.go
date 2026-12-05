package main

// voice.go — Jarvis's brain: turns a spoken sentence (already text) into an action.
//
//	POST /api/voice   {"text": "turn the light to fifty percent"}
//	              →   {"reply": "Desk lamp at 50%.", "understood": true}
//
// The browser does the speech-to-text (Vosk, offline) and says the reply out loud.
// Here we only parse the words and run the action, by calling the SAME handlers the
// buttons use — so validation, Tuya calls and the live updates all work the same.
//
// Vosk gives lowercase words without punctuation and spells numbers out
// ("fifty", "twenty five"), so the parser works on plain lowercase words.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Parsing: text → intent
// ---------------------------------------------------------------------------

type intent struct {
	Kind       string // "scene", "power", "brightness", "dim", "color", "white", "todo", "done", "next", "deadline", "todos", "time", "help"
	Scene      string
	On         bool
	Value      int    // brightness % or step
	Color      string // name from colorNames
	Temp       int    // white: 0 warm … 100 cool
	Title      string // to-do title / to-do to mark done
	Tomorrow   bool
	LightWords string // the sentence, to pick a lamp by name
}

// voiceColor is voice.go's own type (so it doesn't depend on how scenes.go names its colours)
type voiceColor struct{ R, G, B uint8 }

var colorNames = map[string]voiceColor{
	"red":    {R: 255, G: 0, B: 0},
	"green":  {R: 0, G: 255, B: 0},
	"blue":   {R: 0, G: 60, B: 255},
	"purple": {R: 150, G: 0, B: 255},
	"pink":   {R: 255, G: 60, B: 160},
	"orange": {R: 255, G: 110, B: 0},
	"yellow": {R: 255, G: 200, B: 0},
	"cyan":   {R: 0, G: 220, B: 255},
}

// Words Vosk might use for "to-do"
var todoWords = []string{"to do", "todo", "to-do", "task", "reminder"}

func parseIntent(text string, sceneNames []string) (intent, bool) {
	t := " " + normalize(text) + " "
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(t, " "+w+" ") {
				return true
			}
		}
		return false
	}

	// --- questions ---
	switch {
	case has("what can you do", "help"):
		return intent{Kind: "help"}, true
	case has("what time is it", "what's the time", "what is the time"):
		return intent{Kind: "time"}, true
	case has("next deadline", "deadline", "deadlines"):
		return intent{Kind: "deadline"}, true
	case has("what's next", "what is next", "what do i have", "what's on", "what is on", "my day", "today's plan", "agenda", "schedule"):
		return intent{Kind: "next"}, true
	case has("my to dos", "my todos", "my tasks", "read my", "what are my", "how many to dos", "how many tasks"):
		return intent{Kind: "todos"}, true
	}

	// --- add a to-do: "add a to do buy milk", "remind me to call mum tomorrow" ---
	for _, prefix := range []string{"remind me to ", "add a ", "add ", "new ", "create a ", "create "} {
		rest, ok := strings.CutPrefix(strings.TrimSpace(t), prefix)
		if !ok {
			continue
		}
		if prefix == "remind me to " {
			return todoIntent(rest), true
		}
		for _, w := range todoWords {
			if r, ok := strings.CutPrefix(rest, w+" "); ok {
				return todoIntent(strings.TrimPrefix(r, "to ")), true
			}
		}
		// "add buy milk to my list"
		if r, ok := strings.CutSuffix(rest, " to my list"); ok {
			return todoIntent(r), true
		}
	}

	// --- mark done: "mark buy milk as done", "i finished the report", "done buy milk" ---
	if r, ok := strings.CutPrefix(strings.TrimSpace(t), "mark "); ok {
		r = strings.TrimSuffix(strings.TrimSuffix(r, " as done"), " done")
		return intent{Kind: "done", Title: r}, true
	}
	for _, prefix := range []string{"i finished ", "i've finished ", "i have finished ", "i did ", "done with ", "finished ", "done ", "tick off ", "check off "} {
		if r, ok := strings.CutPrefix(strings.TrimSpace(t), prefix); ok && r != "" {
			return intent{Kind: "done", Title: r}, true
		}
	}

	// --- scenes: "study mode", "activate chill", "good night" ---
	for _, name := range sceneNames {
		if has(name+" mode", name+" scene", name+" time", "activate "+name, "start "+name, "run "+name, "set "+name) || strings.TrimSpace(t) == name {
			return intent{Kind: "scene", Scene: name}, true
		}
	}
	if has("good night", "goodnight", "going to sleep", "going to bed") && contains(sceneNames, "sleep") {
		return intent{Kind: "scene", Scene: "sleep"}, true
	}

	// --- the lamp ---
	lampy := has("light", "lights", "lamp", "lamps", "it")
	switch {
	case has("turn on", "switch on", "lights on", "light on", "lamp on") && lampy:
		return intent{Kind: "power", On: true, LightWords: t}, true
	case has("turn off", "switch off", "lights off", "light off", "lamp off") && lampy:
		return intent{Kind: "power", On: false, LightWords: t}, true
	case has("brighter", "more light", "brighten"):
		return intent{Kind: "dim", Value: +20, LightWords: t}, true
	case has("dimmer", "darker", "dim", "less light"):
		return intent{Kind: "dim", Value: -20, LightWords: t}, true
	case has("warm white", "warm light", "warm", "warmer"):
		return intent{Kind: "white", Temp: 10, LightWords: t}, true
	case has("cool white", "cold white", "cool", "cooler", "white", "daylight"):
		return intent{Kind: "white", Temp: 90, LightWords: t}, true
	}
	for name := range colorNames {
		if has(name) && (lampy || has("make", "set", "change", "turn")) {
			return intent{Kind: "color", Color: name, LightWords: t}, true
		}
	}
	// "brightness fifty", "set the light to seventy percent", "lamp at 30"
	if has("brightness", "percent", "%") || (lampy && has("to", "at")) {
		if n, ok := findNumber(t); ok && n >= 0 && n <= 100 {
			return intent{Kind: "brightness", Value: n, LightWords: t}, true
		}
	}

	return intent{}, false
}

func todoIntent(rest string) intent {
	in := intent{Kind: "todo"}
	rest = strings.TrimSpace(rest)
	for _, suf := range []string{" for tomorrow", " tomorrow"} {
		if r, ok := strings.CutSuffix(rest, suf); ok {
			rest, in.Tomorrow = r, true
			break
		}
	}
	rest = strings.TrimSuffix(strings.TrimSuffix(rest, " for today"), " today")
	in.Title = rest
	return in
}

// lowercase, "%" spaced out, apostrophes kept, other punctuation removed
func normalize(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "%", " % "))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '\'', r == '%', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// findNumber reads "50", "fifty", "twenty five", "one hundred" anywhere in the text.
func findNumber(t string) (int, bool) {
	units := map[string]int{"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7,
		"eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15,
		"sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19}
	tens := map[string]int{"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70,
		"eighty": 80, "ninety": 90}
	words := strings.Fields(t)
	for i, w := range words {
		if n, err := strconv.Atoi(w); err == nil {
			return n, true
		}
		if w == "hundred" || (w == "one" && i+1 < len(words) && words[i+1] == "hundred") {
			return 100, true
		}
		if n, ok := tens[w]; ok {
			if i+1 < len(words) {
				if u, ok := units[words[i+1]]; ok && u < 10 {
					return n + u, true
				}
			}
			return n, true
		}
		if n, ok := units[w]; ok && w != "one" { // "one" is too common ("turn on one light")
			return n, true
		}
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// Running: intent → action + reply
// ---------------------------------------------------------------------------

// POST /api/voice
func (s *server) handleVoice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		http.Error(w, `body must be {"text": "..."}`, http.StatusBadRequest)
		return
	}

	names := make([]string, 0, len(s.scenes))
	for n := range s.scenes {
		names = append(names, n)
	}
	in, ok := parseIntent(req.Text, names)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"understood": false,
			"reply":      "Sorry, I didn't get that. Try \"study mode\" or \"what's next\".",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"understood": true, "reply": s.runIntent(r.Context(), in)})
}

// call runs one of our own handlers in-process, as if a button had been pressed.
func (s *server) call(ctx context.Context, h http.HandlerFunc, method string, path map[string]string, body any) (int, []byte) {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, "/", &buf).WithContext(ctx)
	for k, v := range path {
		req.SetPathValue(k, v)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func (s *server) runIntent(ctx context.Context, in intent) string {
	now := time.Now().In(lisbon)
	ok := func(code int) bool { return code < 300 }

	switch in.Kind {
	case "help":
		return "I can run scenes like study mode, turn the lamp on or off, set brightness or a colour, add a to-do, mark one done, and tell you what's next or your next deadline."

	case "time":
		return "It's " + now.Format("15:04") + "."

	case "scene":
		code, _ := s.call(ctx, s.handleRunScene, "POST", map[string]string{"name": in.Scene}, nil)
		if !ok(code) {
			return "I couldn't run " + in.Scene + " mode."
		}
		return strings.ToUpper(in.Scene[:1]) + in.Scene[1:] + " mode."

	case "power", "brightness", "dim", "color", "white":
		return s.runLight(ctx, in)

	case "todo":
		if in.Title == "" {
			return "What should the to-do say?"
		}
		day := now
		if in.Tomorrow {
			day = now.AddDate(0, 0, 1)
		}
		code, _ := s.call(ctx, s.handleCreateTodo, "POST", nil, map[string]any{
			"title": capitalize(in.Title), "day": day.Format("2006-01-02"),
		})
		if !ok(code) {
			return "I couldn't add that to-do."
		}
		when := "today"
		if in.Tomorrow {
			when = "tomorrow"
		}
		return fmt.Sprintf("Added \"%s\" for %s.", capitalize(in.Title), when)

	case "done":
		return s.markDone(ctx, in.Title, now)

	case "todos":
		left := s.todosLeft(ctx, now)
		if len(left) == 0 {
			return "Nothing left for today."
		}
		return fmt.Sprintf("%s left today: %s.", plural(len(left), "to-do", "to-dos"), strings.Join(left, ", "))

	case "deadline":
		var title string
		var due time.Time
		if err := s.db.QueryRow(ctx, `
			SELECT title, due_at FROM deadlines WHERE done_at IS NULL AND due_at > now()
			ORDER BY due_at LIMIT 1`).Scan(&title, &due); err != nil {
			return "You have no upcoming deadlines."
		}
		return fmt.Sprintf("Your next deadline is %s, %s, %s.", title, dayAndTime(due.In(lisbon), now), inDuration(due.Sub(now)))

	case "next":
		var parts []string
		var title string
		var starts time.Time
		end := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, lisbon)
		if err := s.db.QueryRow(ctx, `
			SELECT title, starts_at FROM events WHERE NOT all_day AND starts_at > now() AND starts_at < $1
			ORDER BY starts_at LIMIT 1`, end).Scan(&title, &starts); err == nil {
			parts = append(parts, fmt.Sprintf("Next is %s at %s", title, starts.In(lisbon).Format("15:04")))
		} else {
			parts = append(parts, "No more events today")
		}
		if left := s.todosLeft(ctx, now); len(left) > 0 {
			parts = append(parts, plural(len(left), "to-do", "to-dos")+" left")
		}
		var dl string
		var due time.Time
		if err := s.db.QueryRow(ctx, `
			SELECT title, due_at FROM deadlines WHERE done_at IS NULL AND due_at > now()
			ORDER BY due_at LIMIT 1`).Scan(&dl, &due); err == nil && due.Sub(now) < 72*time.Hour {
			parts = append(parts, fmt.Sprintf("%s is due %s", dl, inDuration(due.Sub(now))))
		}
		return strings.Join(parts, ". ") + "."
	}
	return "Sorry, I can't do that yet."
}

// pickLight: a lamp whose name was said ("desk lamp"), or else the first one.
func (s *server) pickLight(words string) (deviceRow, bool) {
	ids := make([]int64, 0, len(s.lights))
	for id := range s.lights {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return deviceRow{}, false
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if name := normalize(s.byID[id].Name); name != "" && strings.Contains(words, " "+name+" ") {
			return s.byID[id], true
		}
	}
	return s.byID[ids[0]], true
}

func (s *server) runLight(ctx context.Context, in intent) string {
	row, found := s.pickLight(in.LightWords)
	if !found {
		return "You don't have any lights yet."
	}
	id := map[string]string{"id": strconv.FormatInt(row.ID, 10)}
	ensureOn := func() { s.call(ctx, s.handleSetPower, "POST", id, map[string]any{"on": true}) }

	var code int
	var reply string
	switch in.Kind {
	case "power":
		code, _ = s.call(ctx, s.handleSetPower, "POST", id, map[string]any{"on": in.On})
		reply = row.Name + " off."
		if in.On {
			reply = row.Name + " on."
		}
	case "brightness":
		ensureOn()
		v := max(in.Value, 1)
		code, _ = s.call(ctx, s.handleSetBrightness, "POST", id, map[string]any{"pct": v})
		reply = fmt.Sprintf("%s at %d%%.", row.Name, v)
	case "dim":
		st, err := s.lights[row.ID].State()
		if err != nil {
			return "I couldn't reach the lamp."
		}
		v := min(max(st.Brightness+in.Value, 1), 100)
		ensureOn()
		code, _ = s.call(ctx, s.handleSetBrightness, "POST", id, map[string]any{"pct": v})
		reply = fmt.Sprintf("%s at %d%%.", row.Name, v)
	case "color":
		ensureOn()
		c := colorNames[in.Color]
		code, _ = s.call(ctx, s.handleSetColor, "POST", id, map[string]any{"r": c.R, "g": c.G, "b": c.B})
		reply = fmt.Sprintf("%s is %s.", row.Name, in.Color)
	case "white":
		ensureOn()
		code, _ = s.call(ctx, s.handleSetWhite, "POST", id, map[string]any{"temp": in.Temp})
		reply = row.Name + " to cool white."
		if in.Temp < 50 {
			reply = row.Name + " to warm white."
		}
	}
	if code >= 300 {
		return "I couldn't reach the lamp."
	}
	return reply
}

type todoRow struct {
	ID    int64
	Title string
}

func (s *server) todosOpen(ctx context.Context, now time.Time) []todoRow {
	rows, err := s.db.Query(ctx, `
		SELECT id, title FROM todos WHERE day = $1 AND done_at IS NULL ORDER BY position`,
		now.Format("2006-01-02"))
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []todoRow
	for rows.Next() {
		var t todoRow
		if rows.Scan(&t.ID, &t.Title) == nil {
			out = append(out, t)
		}
	}
	return out
}

func (s *server) todosLeft(ctx context.Context, now time.Time) []string {
	var names []string
	for _, t := range s.todosOpen(ctx, now) {
		names = append(names, t.Title)
	}
	return names
}

// markDone ticks off the open to-do (today) whose title best matches what was said.
func (s *server) markDone(ctx context.Context, said string, now time.Time) string {
	best, score := bestMatch(said, s.todosOpen(ctx, now))
	if score < 0.5 {
		return "I couldn't find that to-do for today."
	}
	code, _ := s.call(ctx, s.handleUpdateTodo, "PATCH", map[string]string{"id": strconv.FormatInt(best.ID, 10)},
		map[string]any{"done": true})
	if code >= 300 {
		return "I couldn't update that to-do."
	}
	return fmt.Sprintf("Done: %s.", best.Title)
}

// bestMatch scores each to-do against what was said (0…1): the best of
// "how much of the to-do was said" and "how much of what was said is in the to-do".
// So "the report" matches "Finish the IDS report" (everything said is in it).
func bestMatch(said string, todos []todoRow) (todoRow, float64) {
	stop := map[string]bool{"the": true, "a": true, "an": true, "my": true, "to": true, "do": true, "of": true, "for": true, "it": true}
	content := func(s string) []string {
		var out []string
		for _, w := range strings.Fields(normalize(s)) {
			if !stop[w] {
				out = append(out, stem(w))
			}
		}
		return out
	}
	saidWords := content(said)
	if len(saidWords) == 0 {
		return todoRow{}, 0
	}
	saidSet := map[string]bool{}
	for _, w := range saidWords {
		saidSet[w] = true
	}

	var best todoRow
	bestScore := 0.0
	for _, t := range todos {
		titleWords := content(t.Title)
		if len(titleWords) == 0 {
			continue
		}
		titleSet := map[string]bool{}
		hitTitle := 0
		for _, w := range titleWords {
			titleSet[w] = true
			if saidSet[w] {
				hitTitle++
			}
		}
		hitSaid := 0
		for _, w := range saidWords {
			if titleSet[w] {
				hitSaid++
			}
		}
		sc := max(float64(hitTitle)/float64(len(titleWords)), float64(hitSaid)/float64(len(saidWords)))
		if sc > bestScore {
			best, bestScore = t, sc
		}
	}
	return best, bestScore
}

// stem: a tiny English stemmer so "finished"/"finishing"/"finishes" all become "finish"
func stem(w string) string {
	for _, suf := range []string{"ing", "ed", "es", "s"} {
		if len(w) > len(suf)+2 && strings.HasSuffix(w, suf) {
			return strings.TrimSuffix(w, suf)
		}
	}
	return w
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
