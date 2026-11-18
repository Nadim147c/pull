package sysio

import (
	"io"
	"os"
	"pull/internal/unit"
)

const DefaultBufferSize = 20 * unit.MiB

func AppendFile(dst io.Writer, path string, buf []byte) (int64, error) {
	in, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer in.Close()

	if fDst, ok := dst.(*os.File); ok {
		return copyFileRangeOrFallback(fDst, in, buf)
	}

	return copyBuffer(dst, in, buf)
}

func AppendFiles(dst io.Writer, paths []string, buf []byte) (int64, error) {
	if len(buf) == 0 {
		buf = make([]byte, DefaultBufferSize)
	}

	var total int64
	for _, p := range paths {
		n, err := AppendFile(dst, p, buf)
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func copyBuffer(dst io.Writer, src io.Reader, buf []byte) (int64, error) {
	if len(buf) == 0 {
		buf = make([]byte, DefaultBufferSize)
	}
	return io.CopyBuffer(dst, src, buf)
}
