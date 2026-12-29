package sim

// Wire joins two nodes exactly, without introducing an artificial resistance.
type Wire struct{ Base }

func NewWire(id, a, b string) *Wire { return &Wire{pair(id, a, b)} }
func (*Wire) Stamp(*Stamp)          {}
