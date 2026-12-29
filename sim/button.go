package sim

// Button is a normally open momentary contact. Set Pressed during a hold.
type Button struct {
	Base
	Pressed         bool
	OnOhms, OffOhms float64
}

func NewButton(id, a, b string) *Button {
	return &Button{pair(id, a, b), false, 0.01, 1e12}
}
func (b *Button) Validate() error { return positive(b.OnOhms, b.OffOhms) }
func (b *Button) Stamp(s *Stamp)  { contact(s, b.Pressed, b.OnOhms, b.OffOhms) }
