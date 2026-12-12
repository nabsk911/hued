package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/coder/websocket"
)

type player struct {
	username       string
	ws             *websocket.Conn
	guess          *hsl
	guessSubmitted bool
	send           chan []byte
	totalScore     float64
}

func newPlayer(username string, ws *websocket.Conn) *player {
	return &player{
		username:       username,
		ws:             ws,
		guessSubmitted: false,
		send:           make(chan []byte, 32),
	}
}

func post[T any](r *room, ch chan T, v T) bool {
	select {
	case ch <- v:
		return true
	case <-r.done:
		return false
	}
}

func (p *player) pingLoop(ctx context.Context) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := p.ws.Ping(pctx)
			cancel()
			if err != nil {
				p.ws.CloseNow()
				return
			}
		}
	}
}

func (p *player) leave(room *room) {
	req := leaveReq{player: p, done: make(chan struct{})}
	select {
	case room.leave <- req:
	case <-room.done:
		return
	}
	select {
	case <-req.done:
	case <-room.done:
	}
}

// readLoop reads messages from the socket and forwards it to the room
func (p *player) readLoop(ctx context.Context, room *room) {
	defer p.ws.CloseNow()
	defer p.leave(room)

	for {
		_, data, err := p.ws.Read(ctx)
		if err != nil {
			return
		}
		var env envelope
		if json.Unmarshal(data, &env) != nil {
			continue
		}

		switch env.Type {
		case "guess_submitted":
			var color hsl
			if json.Unmarshal(env.Payload, &color) != nil || !color.valid() {
				continue
			}
			if !post(room, room.guess, guessMsg{player: p, color: color}) {
				return
			}
		case "start":
			if !post(room, room.start, p) {
				return
			}
		case "rounds_changed":
			var b struct {
				Rounds int `json:"totalRounds"`
			}
			if json.Unmarshal(env.Payload, &b) != nil {
				continue
			}
			if !post(room, room.setRounds, roundsMsg{player: p, rounds: b.Rounds}) {
				return
			}
		case "replay":
			if !post(room, room.replay, p) {
				return
			}
		case "leave":
			return
		}
	}
}

// writeLoop write messsges to the socket from players send channel
func (p *player) writeLoop(ctx context.Context, cancel context.CancelFunc) {
	defer p.ws.CloseNow()
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-p.send:
			if !ok {
				return
			}
			wctx, cancelWrite := context.WithTimeout(ctx, 10*time.Second)
			err := p.ws.Write(wctx, websocket.MessageText, msg)
			cancelWrite()
			if err != nil {
				return
			}
		}
	}
}
