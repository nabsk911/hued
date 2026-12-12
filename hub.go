package main

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
)

const (
	maxRooms     = 1000
	roomIDLen    = 5
	roomAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

type hub struct {
	mu    sync.RWMutex
	rooms map[string]*room
}

func newHub() *hub { return &hub{rooms: make(map[string]*room)} }

func generateRoomID(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = roomAlphabet[rand.IntN(len(roomAlphabet))]
	}
	return string(b)
}

func (h *hub) createRoom(totalRounds int) (*room, error) {
	h.mu.Lock()
	if len(h.rooms) >= maxRooms {
		h.mu.Unlock()
		return nil, errors.New("server busy")
	}
	var id string
	for {
		id = generateRoomID(roomIDLen)
		if _, exists := h.rooms[id]; !exists {
			break
		}
	}
	room := newRoom(id, totalRounds)

	h.rooms[id] = room
	h.mu.Unlock()

	go func() {
		defer close(room.done)
		defer h.deleteRoom(room)
		room.run()
	}()
	return room, nil
}

func (h *hub) deleteRoom(r *room) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[r.id] == r {
		delete(h.rooms, r.id)
	}
}

func (h *hub) getRoom(id string) (*room, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	rm, ok := h.rooms[id]
	return rm, ok
}

func (h *hub) randomOpenRoom() (*room, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	open := make([]*room, 0, len(h.rooms))
	for _, rm := range h.rooms {
		if rm.joinable.Load() {
			open = append(open, rm)
		}
	}
	if len(open) == 0 {
		return nil, false
	}
	return open[rand.IntN(len(open))], true
}

func (h *hub) shutdown(ctx context.Context) {
	h.mu.RLock()
	rooms := make([]*room, 0, len(h.rooms))
	for _, rm := range h.rooms {
		rooms = append(rooms, rm)
	}
	h.mu.RUnlock()
	for _, rm := range rooms {
		rm.stop()
	}

	for _, rm := range rooms {
		select {
		case <-rm.done:
		case <-ctx.Done():
			return
		}
	}
}
