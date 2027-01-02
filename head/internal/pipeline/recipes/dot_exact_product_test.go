package recipes

import (
	"math"
	"testing"
)

func TestDoTTotalAmountExactProductGuardV13(t *testing.T) {
	okCases := []struct {
		name                   string
		base, period, duration float64
		want                   float64
	}{
		{"spell 5597 non-integer ticks exact product", 30, 3000, 10000, 100},
		{"spell 5598 non-integer ticks exact product", 60, 3000, 10000, 200},
		{"integer ticks", 10, 3000, 12000, 40},
		{"negative base abs exact product", -30, 3000, 10000, 100},
		{"fireball 133", 1, 2000, 4000, 2},
	}
	for _, tc := range okCases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := DoTTotalAmount(tc.base, tc.period, tc.duration)
			if !ok || got != tc.want {
				t.Fatalf("DoTTotalAmount(%v, %v, %v) = (%v, %v), want (%v, true)",
					tc.base, tc.period, tc.duration, got, ok, tc.want)
			}
		})
	}

	failCases := []struct {
		name                   string
		base, period, duration float64
	}{
		{"fractional total never rounded", 10, 3000, 10000},
		{"fractional 5 over 10000/3000 never rounded", 5, 3000, 10000},
		{"zero period", 30, 0, 10000},
		{"zero duration", 30, 3000, 0},
		{"negative period", 30, -3000, 10000},
		{"negative duration", 30, 3000, -10000},
		{"zero base", 0, 3000, 10000},
		{"zero base negative sign", math.Copysign(0, -1), 3000, 10000},
		{"NaN base", math.NaN(), 3000, 10000},
		{"NaN period", 30, math.NaN(), 10000},
		{"NaN duration", 30, 3000, math.NaN()},
		{"Inf base", math.Inf(1), 3000, 10000},
		{"negative Inf base", math.Inf(-1), 3000, 10000},
		{"Inf period", 30, math.Inf(1), 10000},
		{"Inf duration", 30, 3000, math.Inf(1)},
		{"overflow product Inf q", math.MaxFloat64, 1, 2},
	}
	for _, tc := range failCases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := DoTTotalAmount(tc.base, tc.period, tc.duration)
			if ok || got != 0 {
				t.Fatalf("DoTTotalAmount(%v, %v, %v) = (%v, %v), want (0, false)",
					tc.base, tc.period, tc.duration, got, ok)
			}
		})
	}
}
