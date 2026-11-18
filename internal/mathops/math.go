package mathops

import "math/big"

func RatToFloat64[T ~int64](n, d T) float64 {
	r := new(big.Rat).SetFrac(
		big.NewInt(int64(n)),
		big.NewInt(int64(d)),
	)
	f, _ := r.Float64()
	return f
}
