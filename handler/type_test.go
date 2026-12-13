package handler

import "testing"

func TestIsNilKinds(t *testing.T) {
	var p *int
	var s []int
	var m map[string]int
	var f func()
	var c chan int
	var i any

	for name, v := range map[string]any{
		"pointer":   p,
		"slice":     s,
		"map":       m,
		"func":      f,
		"chan":      c,
		"interface": i,
	} {
		if !IsNil(v) {
			t.Fatalf("%s: expected nil", name)
		}
	}

	for name, v := range map[string]any{
		"int":    1,
		"string": "x",
		"struct": struct{}{},
	} {
		if IsNil(v) {
			t.Fatalf("%s: expected non-nil", name)
		}
	}
}
