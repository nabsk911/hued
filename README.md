# hued.

A small multiplayer color-memory game. Each round the server shows everyone a
color for five seconds; then each player recreates it with hue, saturation and
lightness sliders. The closest guess scores the most points, and the highest
total after the configured number of rounds wins.

## How to play

1. Create a room, join a random open one, or join with a 5-character code or a
   shared `?room=` link.
2. Share the code; the host chooses the number of rounds and starts the game.
3. Each round: a 3-second countdown, 5 seconds to memorize the color, then 20
   seconds to set H/S/L and lock in. Whatever is on your sliders when time runs
   out is submitted automatically.
4. When everyone has locked in (or time runs out), the round is scored and the
   target and guesses are revealed for 5 seconds.
5. After the last round the winner is shown and the host can play again.

## Scoring

Each round is worth up to 10 points, so a game is worth `rounds × 10`. The
score drops as the guess moves away from the target. Hue counts for half of the
difference, saturation and lightness for a quarter each, and the curve is steep
so near-misses still score well but sloppy guesses score close to zero. A
player who doesn't submit a guess scores 0. Players tied at the top of the
final leaderboard all win. See `color.go` for the exact formula.

## Running

Requires Go 1.26.1 or newer (see `go.mod`).

```sh
go run .          # listens on :8080
PORT=3000 go run .
```

Then open <http://localhost:8080>. To try multiplayer on one machine, open a
second tab or browser window and join the same room.

```sh
go build -o hued .    # single binary, the UI is embedded
go test ./...
```

`template/home.html` is embedded with `go:embed`, so rebuild after changing it.
`GET /health` returns `OK` for health checks.

## Layout

| Path                 | Purpose                                                 |
| -------------------- | ------------------------------------------------------- |
| `main.go`            | HTTP server entrypoint, graceful shutdown               |
| `handlers.go`        | Routes, room creation and WebSocket upgrade             |
| `hub.go`             | In-memory room registry and random-room matchmaking     |
| `room.go`            | Per-room state machine (phases, scoring, timers)        |
| `player.go`          | Per-connection read, write and ping loops               |
| `protocol.go`        | Wire message types                                      |
| `color.go`           | Color generation and scoring                            |
| `room_test.go`       | Room unit tests (joining, leaving, guesses)             |
| `template/home.html` | Single-page UI (embedded into the binary at build time) |

## HTTP and WebSocket API

| Endpoint            | Purpose                                                      |
| ------------------- | ------------------------------------------------------------ |
| `POST /room`        | Create a room. Body: `{"rounds": 1-10}`. Returns `{"id"}`.  |
| `POST /room/random` | Pick a random open lobby. Returns `{"id"}`, or 404 if none.  |
| `GET /ws`           | WebSocket. Query: `username` and `room`.                     |
| `GET /health`       | Liveness check.                                              |

Messages are JSON envelopes: `{"type": "...", "payload": {...}}`.

- **Client to server:** `start`, `rounds_changed`, `guess_submitted`, `replay`,
  `leave`.
- **Server to client:** `room_state` (sent once on joining), `player_joined`,
  `player_left`, `rounds_changed`, `guess_submitted`, `phase_changed`.

Phases are `lobby`, `countdown`, `memorize`, `guess`, `reveal` and `finished`.
The server sends each phase's length as `durationMs`, so a client with a wrong
clock still shows the right timer.

A join can be refused with one of these close reasons: `game already started`,
`username taken`, `room full`, `room_closed`.

## Notes

- Rooms live in memory only; restarting the server clears them.
- A room nobody has joined is removed after one minute, and a room is removed
  as soon as its last player leaves.
- Up to 12 players per room, 1–10 rounds, 1000 rooms per server.
- Names are lowercased, trimmed, at most 16 characters, and can't contain
  control or invisible characters. The server enforces this; the UI only
  mirrors it.
- Only the host can start the game, change the round count, or play again. If
  the host leaves, another player becomes host.
- The game can't be joined once it has started.
