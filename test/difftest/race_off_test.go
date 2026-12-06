//go:build !race

package difftest

// raceEnabled is false when the test binary was built without -race.
const raceEnabled = false
