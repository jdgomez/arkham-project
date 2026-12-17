package engine

import "testing"

// FixRolls makes the dice a game rolls through Apply show the given faces, in
// order, until the test ends: the seam that lets a test drive a skill check
// with the dice it states (D17). Rolling more dice than stated fails the test.
// A test that uses it must not run in parallel.
func FixRolls(t *testing.T, faces ...int) {
	t.Helper()
	if faces == nil {
		return
	}
	original := faceOf
	t.Cleanup(func() { faceOf = original })
	faceOf = func(_ int64, rolled int) int {
		if rolled >= len(faces) {
			t.Fatalf("die %d was rolled, but the test fixed only %d", rolled+1, len(faces))
		}
		return faces[rolled]
	}
}
