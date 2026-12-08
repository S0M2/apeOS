package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"
)

// generateTOTP implémente RFC 6238 (SHA-1, 6 chiffres, période 30s).
func generateTOTP(secret string, now time.Time) (code string, remSec int, err error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	if pad := len(clean) % 8; pad != 0 {
		clean += strings.Repeat("=", 8-pad)
	}
	key, err := base32.StdEncoding.DecodeString(clean)
	if err != nil {
		return "", 0, err
	}
	step := uint64(now.Unix() / 30)
	rem := 30 - int(now.Unix()%30)

	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], step)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)

	off := sum[len(sum)-1] & 0x0f
	bin := (uint32(sum[off]&0x7f) << 24) |
		(uint32(sum[off+1]) << 16) |
		(uint32(sum[off+2]) << 8) |
		uint32(sum[off+3])
	return fmt.Sprintf("%06d", bin%1000000), rem, nil
}

// extractOTPSecret lit une ligne otpauth://totp/...?secret=XXX dans une fiche pass.
func extractOTPSecret(body string) string {
	for _, line := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "otpauth://") {
			if u, err := url.Parse(trim); err == nil {
				if sec := u.Query().Get("secret"); sec != "" {
					return sec
				}
			}
		}
	}
	return ""
}

// generatePassword crée un mot de passe cryptographiquement sûr (crypto/rand).
func generatePassword(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*-_=+"
	if length < 8 {
		length = 20
	}
	var sb strings.Builder
	max := big.NewInt(int64(len(charset)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			continue
		}
		sb.WriteByte(charset[n.Int64()])
	}
	return sb.String()
}
