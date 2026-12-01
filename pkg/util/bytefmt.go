package util

import (
	"fmt"
	"math"
)

const unknownSize = "unknown"

var unitArr = []string{"B", "KB", "MB", "GB", "TB", "PB", "EB"}

func ByteFmt(size int64) string {
	if size == 0 {
		return unknownSize
	}
	// Handle negative values
	if size < 0 {
		return unknownSize
	}
	fs := float64(size)
	p := 0
	for n := size; n >= 1024 && p < len(unitArr)-1; n /= 1024 {
		p++
	}
	val := fs / math.Pow(1024, float64(p))
	_, frac := math.Modf(val)
	if frac > 0 {
		return fmt.Sprintf("%.1f%s", math.Floor(val*10)/10, unitArr[p])
	} else {
		return fmt.Sprintf("%d%s", int(val), unitArr[p])
	}
}
