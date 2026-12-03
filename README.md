# color

A small multiplayer color-memory game. Each round the server shows everyone a
color for five seconds; then each player recreates it with hue, saturation and
lightness sliders. The closest guess scores the most points, and the highest
total after the configured number of rounds wins.

## Requirements

- Go 1.26 or newer

## Run

```sh
go run .
```

Then open <http://localhost:8080>.

## Build

```sh
go build -o hued .
./hued
```

## Test

```sh
go test ./...
```

## How to play

1. Create a room, or join one with a 5-character code or a shared `?room=` link.
2. Share the code; the host chooses the number of rounds and starts the game.
3. Memorize the color, then set H/S/L and lock in.
4. When everyone has locked in, the round is scored. After the last round the
   host can play again.

## Layout

| Path                 | Purpose                                                 |
| -------------------- | ------------------------------------------------------- |
| `main.go`            | HTTP server entrypoint                                  |
| `handlers.go`        | Routes, room creation and WebSocket upgrade             |
| `hub.go`             | In-memory room registry                                 |
| `room.go`            | Per-room state machine (phases, scoring, timers)        |
| `player.go`          | Per-connection read, write and ping loops               |
| `protocol.go`        | Wire message types                                      |
| `color.go`           | Color generation and scoring                            |
| `template/home.html` | Single-page UI (embedded into the binary at build time) |

## Notes

- Rooms live in memory only; restarting the server clears them.
- A room nobody has joined is removed after one minute.
- Up to 12 players per room, 1–10 rounds.
