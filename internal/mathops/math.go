package mathops

import (
	"math"
	"math/big"
)

func RatToFloat64[T ~int64](n, d T) float64 {
	if d == 0 {
		return math.NaN()
	}
	r := new(big.Rat).SetFrac(
		big.NewInt(int64(n)),
		big.NewInt(int64(d)),
	)
	f, _ := r.Float64()
	return f
}
