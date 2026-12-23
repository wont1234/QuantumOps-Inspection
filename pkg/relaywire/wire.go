// Package relaywire 定义单个中转机与平台之间的加密轮询协议。
package relaywire

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
)

const Path = "/api/v1/public/alert-relay/exchange"

type Poll struct {
	GroupCapable       bool
	GroupCode, GroupID string
	Binding            string
	ID                 string
	Time               int64
	Ready              bool
	Status             string
	Receipt            string
	Result             string
}
type Delivery struct {
	GroupID string
	ID      string
	Receipt string
	Text    string
}

func ID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func newCipher(token string) (cipher.AEAD, error) {
	key, e := base64.RawURLEncoding.DecodeString(token)
	if e != nil || len(key) != 32 {
		return nil, errors.New("代理令牌格式错误")
	}
	c, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(c)
}

// 请求和应答使用不同附加数据，应答绑定本次随机请求 ID。
func Seal(token, context string, v any) ([]byte, error) {
	c, e := newCipher(token)
	if e != nil {
		return nil, e
	}
	b, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return c.Seal(nil, nil, b, []byte(context)), nil
}
func Open(token, context string, b []byte, v any) error {
	c, e := newCipher(token)
	if e != nil {
		return e
	}
	msg, e := c.Open(nil, nil, b, []byte(context))
	if e != nil {
		return e
	}
	return json.Unmarshal(msg, v)
}
