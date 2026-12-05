package main

// main.go — starts the room dashboard server.
//
// Needs in .env (or the environment):
//   DATABASE_URL=postgres://room:room@localhost:5432/room?sslmode=disable
//   TUYA_ID=...  TUYA_SECRET=...   (only if you have tuya devices)
//   PORT=8080                      (optional)
//
// Token commands (don't start the server):
//   go run . token create <name> | token list | token revoke <name>

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/Cyber-Dragon-18/room-dashboard/server/devices"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	ctx := context.Background()

	if len(os.Args) > 1 && os.Args[1] == "vapid" {
		if err := printVAPIDKeys(); err != nil {
			log.Fatal(err)
		}
		return
	}

	// 1. Connect to Postgres
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("database config: ", err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		log.Fatal("database unreachable (is the room-db container running?): ", err)
	}

	if err := migrate(ctx, db); err != nil {
		log.Fatal(err)
	}

	auth := newAuthStore(db)

	// 2. "go run . token ..." → run the token command and exit (no server)
	if len(os.Args) > 1 && os.Args[1] == "token" {
		if err := auth.runCommand(ctx, os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	// 3. Load the device rows
	rows, err := loadDevices(ctx, db)
	if err != nil {
		log.Fatal("load devices: ", err)
	}

	// 4. Build a driver for every light, using the registry
	h := newHub()
	go h.run() // start the hub's loop

	s := &server{
		devices: rows,
		byID:    map[int64]deviceRow{},
		lights:  map[int64]devices.Light{},
		hub:     h,
		auth:    auth,
		db:      db,
		push:    newPusher(db),
	}
	for _, row := range rows {
		s.byID[row.ID] = row
		if row.Type != "light" {
			continue // sockets come later
		}
		light, err := devices.NewLight(row.Driver, row.ExternalID)
		if err != nil {
			log.Fatalf("device %d (%s): %v", row.ID, row.Name, err)
		}
		s.lights[row.ID] = light
		log.Printf("loaded light %d: %s [%s]", row.ID, row.Name, row.Driver)
	}

	// 5. Load the scenes
	scenes, err := loadScenes(ctx, db)
	if err != nil {
		log.Fatal("load scenes: ", err)
	}
	s.scenes = map[string]scene{}
	for _, sc := range scenes {
		s.scenes[sc.Name] = sc
	}
	log.Printf("loaded %d scenes", len(s.scenes))
	go newNotifier(s).run(ctx)

	// 6. Routes
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/devices", s.handleListDevices)
	mux.HandleFunc("GET /api/devices/{id}", s.handleGetDevice)
	mux.HandleFunc("POST /api/devices/{id}/power", s.handleSetPower)
	mux.HandleFunc("POST /api/devices/{id}/brightness", s.handleSetBrightness)
	mux.HandleFunc("POST /api/devices/{id}/color", s.handleSetColor)
	mux.HandleFunc("POST /api/devices/{id}/white", s.handleSetWhite)

	mux.HandleFunc("GET /api/scenes", s.handleListScenes)
	mux.HandleFunc("POST /api/scenes/{name}/run", s.handleRunScene)

	mux.HandleFunc("GET /api/layouts/{page}", s.handleGetLayout)
	mux.HandleFunc("PUT /api/layouts/{page}", s.handleSaveLayout)
	mux.HandleFunc("GET /ws", s.handleWS)

	mux.HandleFunc("GET /api/todos", s.handleListTodos)
	mux.HandleFunc("POST /api/todos", s.handleCreateTodo)
	mux.HandleFunc("DELETE /api/todos/{id}", s.handleDeleteTodo)
	mux.HandleFunc("PATCH /api/todos/{id}", s.handleUpdateTodo)
	mux.HandleFunc("POST /api/todos/carry-over", s.handleCarryOverTodos)

	mux.HandleFunc("GET /api/events", s.handleListEvents)
	mux.HandleFunc("POST /api/events", s.handleCreateEvent)
	mux.HandleFunc("PATCH /api/events/{id}", s.handleUpdateEvent)
	mux.HandleFunc("DELETE /api/events/{id}", s.handleDeleteEvent)

	mux.HandleFunc("GET /api/deadlines", s.handleListDeadlines)
	mux.HandleFunc("POST /api/deadlines", s.handleCreateDeadline)
	mux.HandleFunc("PATCH /api/deadlines/{id}", s.handleUpdateDeadline)
	mux.HandleFunc("DELETE /api/deadlines/{id}", s.handleDeleteDeadline)

	mux.HandleFunc("GET /api/push/key", s.handlePushKey)
	mux.HandleFunc("POST /api/push/subscribe", s.handlePushSubscribe)
	mux.HandleFunc("POST /api/push/unsubscribe", s.handlePushUnsubscribe)
	mux.HandleFunc("POST /api/push/test", s.handlePushTest)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PATCH /api/settings", s.handleUpdateSettings)
	mux.HandleFunc("POST /api/voice", s.handleVoice)

	webDir := os.Getenv("WEB_DIR")
	if webDir == "" {
		webDir = "../web/build"
	}
	mux.Handle("/", spaHandler(webDir))

	// 7. Start — the whole mux is wrapped by the auth middleware,
	// so every route needs a token except the public paths (/health).
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, auth.middleware(mux)))
}
