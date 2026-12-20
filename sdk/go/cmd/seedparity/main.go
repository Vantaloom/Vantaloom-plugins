// Package main dumps JSON of `SeededRandom` floats and `StressPath` strings so
// `scripts/backend-stress/verify-seed-parity.mjs` can assert 100% bit-exact parity with TypeScript `mock-scale.ts`.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"vantaloom.dev/sdk/go/plugintest"
)

func main() {
	rng := plugintest.SeededRandom(20261204)
	floats := make([]float64, 1000)
	for i := range floats {
		floats[i] = rng()
	}

	paths := make([]string, 500)
	for i := range paths {
		paths[i] = plugintest.StressPath(i)
	}

	mdRng := plugintest.SeededRandom(424242)
	markdownSample := plugintest.FuzzMarkdown(mdRng)
	userSample := plugintest.FuzzUserMessage(mdRng)

	out := map[string]any{
		"floats":   floats,
		"paths":    paths,
		"markdown": markdownSample,
		"userMsg":  userSample,
	}
	enc := json.NewEncoder(os.Stdout)
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
