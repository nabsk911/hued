package main

import (
	"encoding/json"
	"log"
)

type envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

type playerView struct {
	Username string `json:"username"`
	Host     string `json:"host,omitempty"`
}

// Leaderboard entry
type lbEntry struct {
	Username   string  `json:"username"`
	TotalScore float64 `json:"totalScore"`
}

type roundEntry struct {
	Username string  `json:"username"`
	Guess    *hsl    `json:"guess"`
	Score    float64 `json:"score"`
}

type roundResult struct {
	Target  hsl          `json:"target"`
	Entries []roundEntry `json:"entries"`
}

type phaseMsg struct {
	Phase       phase        `json:"phase"`
	Round       int          `json:"round"`
	TotalRounds int          `json:"totalRounds"`
	Deadline    int64        `json:"deadline"`
	Target      *hsl         `json:"target,omitempty"`
	DurationMs  int64        `json:"durationMs"`
	Result      *roundResult `json:"result,omitempty"`
	Leaderboard []lbEntry    `json:"leaderboard,omitempty"`
}

type roomState struct {
	You         string       `json:"you"`
	RoomID      string       `json:"roomId"`
	Host        string       `json:"host"`
	TotalRounds int          `json:"totalRounds"`
	Players     []playerView `json:"players"`
}

func encode(t string, payload any) []byte {
	raw, err := json.Marshal(payload)
	if err != nil {
		log.Printf("encode %q payload: %v", t, err)
		raw = []byte("null")
	}
	b, err := json.Marshal(envelope{Type: t, Payload: raw})
	if err != nil {
		// The envelope only holds a string and a RawMessage, so this cannot
		// normally happen. Keep the wire format valid if it ever does.
		log.Printf("encode %q envelope: %v", t, err)
		return []byte(`{"type":"error","payload":{"message":"internal error"}}`)
	}
	return b
}
