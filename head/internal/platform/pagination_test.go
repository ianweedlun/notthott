package platform

import (
	"math"
	"testing"
)

func TestPageOffsetOverflows(t *testing.T) {
	cases := []struct {
		page, pageSize int
		want           bool
	}{
		{1, 50, false},
		{2, 50, false},
		{99999, 50, false},
		{math.MaxInt/50 + 1, 50, false},
		{math.MaxInt/50 + 2, 50, true},
		{math.MaxInt, 50, true},
		{math.MaxInt/60 + 1, 60, false},
		{math.MaxInt/60 + 2, 60, true},
		{math.MaxInt, 60, true},
		{math.MaxInt, 1, false},
		{0, 50, false},
		{-1, 50, false},
		{5, 0, false},
	}
	for _, tc := range cases {
		if got := PageOffsetOverflows(tc.page, tc.pageSize); got != tc.want {
			t.Errorf("PageOffsetOverflows(%d, %d) = %v, want %v", tc.page, tc.pageSize, got, tc.want)
		}
	}
}
