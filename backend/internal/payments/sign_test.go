package payments_test

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
)

func monnifySign(secret, body []byte) string {
	m := hmac.New(sha512.New, secret)
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}
