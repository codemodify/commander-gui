//go:build !race

package panes

// raceSlowdown stretches the live tests' waits under the race detector.
const raceSlowdown = 1
