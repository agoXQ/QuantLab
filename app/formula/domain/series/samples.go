package series

// Samples is a borrowed, ordered window. Callers must not retain it beyond
// the evaluation. Both a Series and the replay adapter can expose this view.
type Samples interface {
	Len() int
	At(i int) float64
}
