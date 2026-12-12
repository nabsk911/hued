package main

import (
	"fmt"
	"testing"
	"time"
)

func newTestRoom(t *testing.T, rounds int) *room {
	t.Helper()
	r := newRoom("ABCD2", rounds)
	t.Cleanup(func() {
		r.stopTimer()
		r.stopIdle()
	})
	return r
}

func tryJoin(r *room, name string) (*player, error) {
	p := newPlayer(name, nil)
	req := joinReq{player: p, result: make(chan error, 1)}
	r.handleJoin(req)
	return p, <-req.result
}

func join(t *testing.T, r *room, name string) *player {
	t.Helper()
	p, err := tryJoin(r, name)

	if err != nil {
		t.Fatalf("join %q: %v", name, err)
	}
	return p
}

func TestJoinRejections(t *testing.T) {
	t.Run("duplicate_username", func(t *testing.T) {
		room := newTestRoom(t, 3)
		join(t, room, "nabs")

		if _, err := tryJoin(room, "nabs"); err == nil || err.Error() != "username taken" {
			t.Fatalf("err = %v, want username taken", err)
		}

		if len(room.players) != 1 {
			t.Fatalf("players = %d, want 1", len(room.players))
		}
	})

	t.Run("room_full", func(t *testing.T) {
		room := newTestRoom(t, 3)

		for i := range maxPlayers {
			join(t, room, fmt.Sprintf("p%d", i))
		}

		if _, err := tryJoin(room, "extra"); err == nil || err.Error() != "room full" {
			t.Fatalf("err = %v, want room full", err)
		}
	})

	t.Run("game_already_started", func(t *testing.T) {
		room := newTestRoom(t, 3)
		nabs := join(t, room, "nabs")
		room.handleStart(nabs)

		if _, err := tryJoin(room, "late"); err == nil || err.Error() != "game already started" {
			t.Fatalf("err = %v, want game already started", err)
		}
	})
}

func TestLeaveAppliesBeforeReturning(t *testing.T) {
	r := newRoom("ABCD3", 3)
	go r.run()

	p := newPlayer("nabs", nil)
	req := joinReq{player: p, result: make(chan error, 1)}
	select {
	case r.join <- req:
	case <-time.After(time.Second):
		t.Fatal("join timed out")
	}
	if err := <-req.result; err != nil {
		t.Fatalf("join: %v", err)
	}
	if !r.joinable.Load() {
		t.Fatal("a one-player lobby should be joinable")
	}

	p.leave(r)

	if len(r.players) != 0 {
		t.Fatalf("players = %d after leave, want 0", len(r.players))
	}
	if r.joinable.Load() {
		t.Fatal("room still joinable after its last player left")
	}
}

func TestGuessSubmitted(t *testing.T) {
	room := newTestRoom(t, 3)
	nabs := join(t, room, "nabs")
	join(t, room, "bob")

	room.handleStart(nabs)
	room.advance() // countdown to memorize
	room.advance() // memorize to guess

	guess := guessMsg{player: nabs, color: hsl{
		H: 200,
		S: 30,
		L: 20,
	}}
	room.handleGuess(guess)

	if !nabs.guessSubmitted {
		t.Fatal("guess not submitted")
	}
}
