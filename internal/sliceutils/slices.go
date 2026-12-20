package sliceutils

func Equal[T comparable](a, b []T) bool {
	al := len(a)
	bl := len(b)
	if al != bl {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
