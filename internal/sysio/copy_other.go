//go:build !linux

package sysio

import (
	"os"
)

func copyFileRangeOrFallback(dst, src *os.File, buf []byte) (int64, error) {
	return copyBuffer(dst, src, buf)
}
