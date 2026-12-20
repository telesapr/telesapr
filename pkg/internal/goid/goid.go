// Package goid tells goroutines apart.
package goid

import (
	"runtime"
	"strconv"
	"strings"
)

// Current is the id of the calling goroutine, which no other has had or
// will have. Go only tells it in a stack trace: "goroutine 12 [running]:".
func Current() int64 {
	var buf [40]byte
	fields := strings.Fields(string(buf[:runtime.Stack(buf[:], false)]))
	if len(fields) < 2 {
		return -1
	}
	id, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return -1
	}
	return id
}
