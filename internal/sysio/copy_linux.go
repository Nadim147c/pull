//go:build linux

package sysio

import (
	"errors"
	"io"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func copyFileRangeOrFallback(dst, src *os.File, buf []byte) (int64, error) {
	info, err := src.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return copyBuffer(dst, src, buf)
	}

	remain := info.Size()
	if remain == 0 {
		return 0, nil
	}

	var total int64
	srcFD := int(src.Fd())
	dstFD := int(dst.Fd())

	for remain > 0 {
		n, err := unix.CopyFileRange(srcFD, nil, dstFD, nil, int(min(remain, 1<<30)), 0)
		if err == nil {
			if n == 0 {
				break
			}
			total += int64(n)
			remain -= int64(n)
			continue
		}

		if errors.Is(err, syscall.EINTR) {
			continue
		}

		if errors.Is(err, syscall.EXDEV) ||
			errors.Is(err, syscall.ENOSYS) ||
			errors.Is(err, syscall.EINVAL) ||
			errors.Is(err, syscall.EOPNOTSUPP) {
			restCopied, fallbackErr := io.CopyBuffer(dst, io.LimitReader(src, remain), buf)
			return total + restCopied, fallbackErr
		}

		return total, err
	}

	return total, nil
}
