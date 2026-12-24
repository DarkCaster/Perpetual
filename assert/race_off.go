//go:build !race

package assert

func IsRaceEnabled() bool {
	return false
}
