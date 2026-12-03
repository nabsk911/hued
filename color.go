package main

import (
	"math"
	"math/rand/v2"
)

const (
	maxScore    = 10.0
	hueWeight   = 0.5
	satWeight   = 0.25
	lightWeight = 0.25
	strictness  = 4.0
)

func randomColor() *hsl {
	return &hsl{H: rand.IntN(360), S: 50 + rand.IntN(51), L: 30 + rand.IntN(41)}
}

func absolute(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func scoreGuess(answer, guess hsl) float64 {
	ansH := ((answer.H % 360) + 360) % 360
	guessH := ((guess.H % 360) + 360) % 360

	dh := absolute(ansH - guessH)
	if dh > 180 {
		dh = 360 - dh
	}
	ds := absolute(answer.S - guess.S)
	dl := absolute(answer.L - guess.L)

	diff := hueWeight*float64(dh)/180 +
		satWeight*float64(ds)/100 +
		lightWeight*float64(dl)/100
	if diff > 1 {
		diff = 1
	}

	sc := maxScore * math.Pow(1-diff, strictness)
	return math.Round(sc*100) / 100
}
