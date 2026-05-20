package maputil

func Map[T, V any](slice []T, fn func(T) V) []V {
	result := make([]V, len(slice))
	for i, v := range slice {
		result[i] = fn(v)
	}
	return result
}
