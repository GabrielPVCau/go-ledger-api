package postgres

import "testing"

func TestSortAccountIDs(t *testing.T) {
	tests := []struct {
		name       string
		a          int
		b          int
		wantFirst  int
		wantSecond int
	}{
		{name: "already ascending", a: 1, b: 2, wantFirst: 1, wantSecond: 2},
		{name: "descending order swapped", a: 2, b: 1, wantFirst: 1, wantSecond: 2},
		{name: "large gap descending", a: 100, b: 5, wantFirst: 5, wantSecond: 100},
		{name: "equal ids", a: 42, b: 42, wantFirst: 42, wantSecond: 42},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotFirst, gotSecond := sortAccountIDs(tc.a, tc.b)
			if gotFirst != tc.wantFirst || gotSecond != tc.wantSecond {
				t.Fatalf("sortAccountIDs(%d, %d) = (%d, %d), want (%d, %d)",
					tc.a, tc.b, gotFirst, gotSecond, tc.wantFirst, tc.wantSecond)
			}
		})
	}
}
