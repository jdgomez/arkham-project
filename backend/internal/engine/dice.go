package engine

// Dice is the source of die rolls. The engine takes it as a seam so rule tests
// can state their dice explicitly (D17).
type Dice interface {
	// Roll returns one six-sided die, from 1 to 6.
	Roll() int
}
