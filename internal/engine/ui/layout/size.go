package layout

// Sized is implemented by anything that can report its own footprint.
// This lets Row position heterogeneous elements without the caller having
// to build a separate slice of dimensions.
type Sized interface {
	Width() int
	Height() int
}

type Size struct {
	W, H int
}

func (s Size) Width() int  { return s.W }
func (s Size) Height() int { return s.H }
