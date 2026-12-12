package main

import (
	"errors"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

type phase string

const maxPlayers int = 12

const (
	phaseLobby     phase = "lobby"
	phaseCountdown phase = "countdown"
	phaseMemorize  phase = "memorize"
	phaseGuess     phase = "guess"
	phaseReveal    phase = "reveal"
	phaseFinished  phase = "finished"
)

type hsl struct {
	H int `json:"h"`
	S int `json:"s"`
	L int `json:"l"`
}

type joinReq struct {
	player *player
	result chan error
}

type leaveReq struct {
	player *player
	done   chan struct{}
}

type guessMsg struct {
	player *player
	color  hsl
}

type roundsMsg struct {
	player *player
	rounds int
}

type room struct {
	id            string
	players       map[string]*player
	host          string
	phase         phase
	phaseDeadline time.Time
	timer         *time.Timer
	timerC        <-chan time.Time
	idleTimer     *time.Timer
	idleC         <-chan time.Time
	currentRound  int
	totalRounds   int
	setRounds     chan roundsMsg
	targetColor   hsl

	join     chan joinReq
	leave    chan leaveReq
	guess    chan guessMsg
	start    chan *player
	replay   chan *player
	done     chan struct{}
	quit     chan struct{}
	quitOnce sync.Once

	joinable atomic.Bool
}

var roomIdleTimeout = time.Minute

func newRoom(id string, totalRounds int) *room {
	r := &room{
		id:          id,
		players:     make(map[string]*player),
		phase:       phaseLobby,
		totalRounds: totalRounds,
		setRounds:   make(chan roundsMsg),
		join:        make(chan joinReq),
		leave:       make(chan leaveReq, 16),
		guess:       make(chan guessMsg, 16),
		start:       make(chan *player, 4),
		replay:      make(chan *player, 4),
		done:        make(chan struct{}),
		quit:        make(chan struct{}),
	}
	r.idleTimer = time.NewTimer(roomIdleTimeout)
	r.idleC = r.idleTimer.C
	return r
}

func (r *room) stop() {
	r.quitOnce.Do(func() { close(r.quit) })
}

func (r *room) stopIdle() {
	if r.idleTimer != nil {
		r.idleTimer.Stop()
		r.idleTimer = nil
	}
	r.idleC = nil
}

func (r *room) closeConns() {
	var wg sync.WaitGroup
	for _, p := range r.players {
		if p.ws == nil {
			continue
		}
		wg.Add(1)
		go func(p *player) {
			defer wg.Done()
			p.ws.Close(websocket.StatusGoingAway, "server shutting down")
		}(p)
	}
	wg.Wait()
}

func (r *room) run() {
	defer r.joinable.Store(false)
	defer r.stopTimer()
	defer r.stopIdle()

	for {
		select {
		case req := <-r.join:
			r.handleJoin(req)
		case req := <-r.leave:
			last := r.handleLeave(req.player)
			close(req.done)
			if last {
				return
			}
		case player := <-r.start:
			r.handleStart(player)
		case guess := <-r.guess:
			r.handleGuess(guess)
		case player := <-r.replay:
			r.handleReplay(player)
		case rdMsg := <-r.setRounds:
			r.handleSetRounds(rdMsg)
		case <-r.timerC:
			r.advance()
		case <-r.idleC:
			if len(r.players) == 0 {
				return
			}
			r.idleC = nil
		case <-r.quit:
			r.closeConns()
			return
		}
	}
}

func (r *room) handleJoin(req joinReq) {
	player := req.player
	if r.phase != phaseLobby {
		req.result <- errors.New("game already started")
		return
	}

	_, taken := r.players[player.username]

	if taken {
		req.result <- errors.New("username taken")
		return
	}

	if len(r.players) >= maxPlayers {
		req.result <- errors.New("room full")
		return
	}

	if r.host == "" {
		r.host = player.username
	}

	if len(r.players) == 0 {
		r.stopIdle()
	}
	r.players[player.username] = player
	r.refreshJoinable()
	req.result <- nil

	r.sendTo(player, encode("room_state", r.snapshot(player)))
	r.broadcastExcept(player.username, encode("player_joined", playerView{
		Username: player.username,
	}))
}

func (r *room) handleLeave(player *player) bool {
	current, ok := r.players[player.username]
	if !ok || current != player {
		return false
	}

	delete(r.players, player.username)
	r.refreshJoinable()
	close(player.send)

	if len(r.players) == 0 {
		return true
	}

	if player.username == r.host {
		r.host = r.promoteHost()
	}
	r.broadcast(encode("player_left", playerView{
		Username: player.username,
		Host:     r.host,
	}))

	if r.phase == phaseGuess && r.allSubmitted() {
		r.finishRound()
	}
	return false
}

func (r *room) handleStart(player *player) {
	if player.username != r.host || r.phase != phaseLobby {
		return
	}

	r.currentRound = 0
	r.nextRound()
}

func (r *room) handleSetRounds(rounds roundsMsg) {
	if r.host != rounds.player.username || r.phase != phaseLobby {
		return
	}
	if rounds.rounds < minRounds || rounds.rounds > maxRounds {
		return
	}
	r.totalRounds = rounds.rounds
	r.broadcast(encode("rounds_changed", map[string]int{"totalRounds": rounds.rounds}))
}

func (r *room) handleReplay(player *player) {
	if player.username != r.host || r.phase != phaseFinished {
		return
	}

	for _, pl := range r.players {
		pl.totalScore, pl.guess = 0, nil
	}
	r.currentRound = 0
	r.enterPhase(phaseLobby, 0, nil)
}

func (r *room) handleGuess(guess guessMsg) {
	if cur, ok := r.players[guess.player.username]; !ok || cur != guess.player || cur.guessSubmitted {
		return
	}
	if r.phase != phaseGuess {
		return
	}

	color := guess.color
	player := guess.player

	player.guess = &color
	player.guessSubmitted = true
	r.broadcast(encode("guess_submitted", playerView{Username: player.username}))
	if r.allSubmitted() {
		r.finishRound()
	}
}

func (r *room) stopTimer() {
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	r.timerC = nil
}

func (r *room) enterPhase(phase phase, duration time.Duration, extra func(*phaseMsg)) {
	r.stopTimer()
	r.phase = phase
	r.refreshJoinable()
	msg := phaseMsg{Phase: phase, Round: r.currentRound, TotalRounds: r.totalRounds}
	if duration > 0 {
		r.phaseDeadline = time.Now().Add(duration)
		r.timer = time.NewTimer(duration)
		r.timerC = r.timer.C
		msg.Deadline = r.phaseDeadline.UnixMilli()
		msg.DurationMs = duration.Milliseconds()
	} else {
		r.phaseDeadline = time.Time{}
	}
	if extra != nil {
		extra(&msg)
	}

	r.broadcast(encode("phase_changed", msg))
}

func (r *room) advance() {
	switch r.phase {
	case phaseCountdown:
		r.targetColor = *randomColor()
		r.enterPhase(phaseMemorize, time.Second*5, func(m *phaseMsg) { m.Target = &r.targetColor })
	case phaseMemorize:
		r.enterPhase(phaseGuess, time.Second*20, nil)
	case phaseGuess:
		r.finishRound()
	case phaseReveal:
		if r.currentRound >= r.totalRounds {
			r.finishGame()
		} else {
			r.nextRound()
		}
	default:
		r.stopTimer()
	}

}

func (r *room) finishRound() {
	entries := make([]roundEntry, 0, len(r.players))

	for username, p := range r.players {
		score := 0.0
		if p.guess != nil {
			score = scoreGuess(r.targetColor, *p.guess)
		}
		p.totalScore += score
		entries = append(entries, roundEntry{
			Username: username, Guess: p.guess, Score: score,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Score > entries[j].Score
	})

	result := roundResult{Target: r.targetColor, Entries: entries}
	lb := r.leaderboard()
	r.enterPhase(phaseReveal, 5*time.Second, func(m *phaseMsg) {
		m.Result = &result
		m.Leaderboard = lb
	})
}

func (r *room) nextRound() {
	r.currentRound++
	for _, p := range r.players {
		p.guess = nil
		p.guessSubmitted = false
	}

	r.enterPhase(phaseCountdown, 3*time.Second, nil)
}

func (r *room) finishGame() {
	lb := r.leaderboard()
	r.enterPhase(phaseFinished, 0, func(m *phaseMsg) { m.Leaderboard = lb })
}

// --------------- Helpers ------------ //
func (r *room) refreshJoinable() {
	r.joinable.Store(r.phase == phaseLobby && len(r.players) > 0 && len(r.players) < maxPlayers)
}

func (r *room) allSubmitted() bool {
	if len(r.players) == 0 {
		return false
	}
	for _, p := range r.players {
		if p.guess == nil {
			return false
		}
	}
	return true
}

func (c hsl) valid() bool {
	return c.H >= 0 && c.H < 360 && c.S >= 0 && c.S <= 100 && c.L >= 0 && c.L <= 100
}

func (r *room) promoteHost() string {
	var next *player
	for _, p := range r.players {
		next = p
	}
	if next == nil {
		return ""
	}
	return next.username
}

func (r *room) leaderboard() []lbEntry {
	players := make([]*player, 0, len(r.players))
	for _, player := range r.players {
		players = append(players, player)
	}
	sort.SliceStable(players, func(i, j int) bool { return players[i].totalScore > players[j].totalScore })
	out := make([]lbEntry, len(players))

	for i, p := range players {
		out[i] = lbEntry{Username: p.username, TotalScore: p.totalScore}
	}

	return out
}

func (r *room) snapshot(you *player) roomState {
	views := make([]playerView, 0, len(r.players))
	for _, p := range r.players {
		views = append(views, playerView{Username: p.username})
	}

	return roomState{
		You:         you.username,
		RoomID:      r.id,
		Host:        r.host,
		TotalRounds: r.totalRounds,
		Players:     views,
	}
}

// --------------- Send/Broadcast ------------ //
func (r *room) sendTo(player *player, msg []byte) {
	select {
	case player.send <- msg:
	default:
		player.ws.CloseNow()
	}
}

func (r *room) broadcast(b []byte) {
	for _, p := range r.players {
		r.sendTo(p, b)
	}
}

func (r *room) broadcastExcept(un string, msg []byte) {
	for username, p := range r.players {
		if username != un {
			r.sendTo(p, msg)
		}
	}
}
