package utils

import (
	"time"
)

// GenerateTimestamp generates Unix timestamp for unique filename
func GenerateTimestamp() int64 {
	return time.Now().Unix()
}
