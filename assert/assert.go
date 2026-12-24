// based on ideas from https://github.com/go-simpler/assert

package assert

import (
	"errors"
	"reflect"
)

// TB is a tiny subset of [testing.TB].
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
}

func True(t TB, got bool, formatAndArgs ...any) {
	t.Helper()
	if !reflect.DeepEqual(got, true) {
		fail(t, formatAndArgs, "assert failed")
	}
}

func False(t TB, got bool, formatAndArgs ...any) {
	t.Helper()
	if !reflect.DeepEqual(got, false) {
		fail(t, formatAndArgs, "assert failed")
	}
}

// Equal asserts that two values are equal.
func Equal[V any](t TB, got, want V, formatAndArgs ...any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		fail(t, formatAndArgs, "values are not equal\ngot:  %v\nwant: %v", got, want)
	}
}

// NoErr asserts that the error is nil.
func NoErr(t TB, err error, formatAndArgs ...any) {
	t.Helper()
	if err != nil {
		fail(t, formatAndArgs, "unexpected error: %v", err)
	}
}

// IsErr asserts that [errors.Is](err, target) is true.
func IsErr(t TB, err, target error, formatAndArgs ...any) {
	t.Helper()
	if !errors.Is(err, target) {
		fail(t, formatAndArgs, "errors.Is() mismatch\ngot:  %v\nwant: %v", err, target)
	}
}

// AsErr asserts that [errors.As](err, target) is true.
func AsErr(t TB, err error, target any, formatAndArgs ...any) {
	t.Helper()
	if !errors.As(err, target) {
		typ := reflect.TypeOf(target).Elem() // dereference the pointer to get the real type.
		fail(t, formatAndArgs, "errors.As() mismatch\ngot:  %T\nwant: %s", err, typ)
	}
}

// Panics asserts that the given function panics with the argument v.
// If v is nil, the panic argument is ignored.
func Panics(t TB, fn func(), v any, formatAndArgs ...any) {
	t.Helper()
	defer func() {
		t.Helper()
		switch r := recover(); {
		case r == nil:
			fail(t, formatAndArgs, "the function didn't panic")
		case v != nil && !reflect.DeepEqual(r, v):
			fail(t, nil, "panic argument mismatch\ngot:  %v\nwant: %v", r, v)
		}
	}()
	fn()
}

func fail(t TB, customFormatAndArgs []any, format string, args ...any) {
	t.Helper()
	if len(customFormatAndArgs) > 0 {
		format = customFormatAndArgs[0].(string)
		args = customFormatAndArgs[1:]
	}
	t.Fatalf(format, args...)
}
