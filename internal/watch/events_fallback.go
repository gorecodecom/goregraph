//go:build !darwin || !cgo

package watch

func watchFileEvents(string) (<-chan struct{}, func()) {
	return nil, nil
}
