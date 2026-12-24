package class

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
)

// Join codes are copied from a whiteboard, so the alphabet has no characters
// that look alike (0/o, 1/l/i).
const (
	joinCodeAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"
	joinCodeLength   = 6
)

func randomJoinCode() (string, error) {
	b := make([]byte, joinCodeLength)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(joinCodeAlphabet))))
		if err != nil {
			return "", fmt.Errorf("generate join code: %w", err)
		}
		b[i] = joinCodeAlphabet[n.Int64()]
	}
	return string(b), nil
}

func normalizeJoinCode(code string) string {
	return strings.ToLower(strings.TrimSpace(code))
}
