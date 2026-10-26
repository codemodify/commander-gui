//go:build race

package panes

// raceSlowdown stretches the live tests' waits under the race detector,
// which makes the window's start (the features, the panes, the first
// listings over the daemon) several times slower.
const raceSlowdown = 6
