package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/coder/websocket"
)

const (
	minRounds      = 1
	maxRounds      = 10
	maxUsernameLen = 16
)

//go:embed template/home.html
var homePage []byte

func normalizeUsername(raw string) (string, bool) {
	name := strings.ToLower(strings.Join(strings.Fields(raw), " "))
	if name == "" || utf8.RuneCountInString(name) > maxUsernameLen {
		return "", false
	}
	for _, r := range name {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return "", false
		}
	}
	return name, true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		log.Printf("JSON error: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		if _, err := w.Write([]byte(`{"message":"internal error"}`)); err != nil {
			log.Printf("JSON fallback write error: %v", err)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		log.Printf("JSON write error: %v", err)
	}
}

func (h *hub) setupRoutes() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(homePage)
	})

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	mux.HandleFunc("POST /room", h.handleCreateRoom)
	mux.HandleFunc("POST /room/random", h.handleRandomRoom)
	mux.HandleFunc("GET /ws", h.handleWS)

	return mux
}

func (h *hub) handleCreateRoom(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Rounds int `json:"rounds"`
	}

	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "invalid request body"})
		return
	}

	if body.Rounds < minRounds || body.Rounds > maxRounds {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "rounds must be between 1 and 10"})
		return
	}

	room, err := h.createRoom(body.Rounds)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": room.id})
}

func (h *hub) handleRandomRoom(w http.ResponseWriter, r *http.Request) {
	room, ok := h.randomOpenRoom()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "no open rooms"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": room.id})
}

func (h *hub) handleWS(w http.ResponseWriter, r *http.Request) {
	username, ok := normalizeUsername(r.URL.Query().Get("username"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"message": "invalid username",
		})
		return
	}
	roomID := r.URL.Query().Get("room")

	room, ok := h.getRoom(roomID)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"message": "room not found",
		})
		return
	}

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}

	joinRoom(r.Context(), username, room, conn)
}

func joinRoom(ctx context.Context, username string, rm *room, conn *websocket.Conn) {
	defer conn.CloseNow()

	p := newPlayer(username, conn)
	req := joinReq{player: p, result: make(chan error, 1)}

	select {
	case rm.join <- req:
	case <-rm.done:
		conn.Close(websocket.StatusGoingAway, "room_closed")
		return
	case <-ctx.Done():
		return
	}

	select {
	case err := <-req.result:
		if err != nil {
			conn.Close(websocket.StatusPolicyViolation, err.Error())
			return
		}
	case <-rm.done:
		conn.Close(websocket.StatusGoingAway, "room_closed")
		return
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go p.writeLoop(ctx, cancel)
	go p.pingLoop(ctx)
	p.readLoop(ctx, rm)
}
