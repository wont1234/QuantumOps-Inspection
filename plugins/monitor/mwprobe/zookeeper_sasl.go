package mwprobe

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
)

func (z *zkWire) digestMD5(username, password, realm, uri string) error {
	challenge, err := z.sasl("")
	if err != nil {
		return err
	}
	fields, err := digestDirectives(challenge)
	if err != nil {
		return err
	}
	nonce := fields["nonce"]
	if nonce == "" || fields["algorithm"] != "md5-sess" || !containsDigestQOP(fields["qop"]) {
		return fmt.Errorf("不支持的 DIGEST-MD5 challenge")
	}
	if realm == "" {
		realm = fields["realm"]
	}
	cnonce := randomToken(18)
	response := digestResponse(username, realm, password, nonce, cnonce, uri, true)
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace
	token := fmt.Sprintf(`username="%s",realm="%s",nonce="%s",cnonce="%s",nc=00000001,qop=auth,digest-uri="%s",response=%s,charset=utf-8`,
		quote(username), quote(realm), quote(nonce), cnonce, quote(uri), response)
	result, err := z.sasl(token)
	if err != nil {
		return err
	}
	proof, err := digestDirectives(result)
	if err != nil {
		return err
	}
	expected := digestResponse(username, realm, password, nonce, cnonce, uri, false)
	if subtle.ConstantTimeCompare([]byte(proof["rspauth"]), []byte(expected)) != 1 {
		return fmt.Errorf("服务端 DIGEST-MD5 证明不匹配")
	}
	return nil
}

// DIGEST-MD5 使用 RFC 2831 规定的 md5-sess 计算客户端响应和服务端证明。
func digestResponse(username, realm, password, nonce, cnonce, uri string, client bool) string {
	initial := md5.Sum([]byte(username + ":" + realm + ":" + password))
	a1 := md5.Sum(append(initial[:], []byte(":"+nonce+":"+cnonce)...))
	a2 := ":" + uri
	if client {
		a2 = "AUTHENTICATE" + a2
	}
	a2Hash := md5.Sum([]byte(a2))
	response := md5.Sum([]byte(fmt.Sprintf("%x:%s:00000001:%s:auth:%x", a1, nonce, cnonce, a2Hash)))
	return hex.EncodeToString(response[:])
}

func digestDirectives(data string) (map[string]string, error) {
	values := make(map[string]string)
	for rest := strings.TrimSpace(data); rest != ""; rest = strings.TrimSpace(rest) {
		key, value, found := strings.Cut(rest, "=")
		key = strings.TrimSpace(key)
		if !found || key == "" || strings.ContainsAny(key, `,"`) {
			return nil, fmt.Errorf("无效的 SASL directive")
		}
		value = strings.TrimSpace(value)
		var decoded string
		if strings.HasPrefix(value, `"`) {
			var field strings.Builder
			closed := false
			for i := 1; i < len(value); i++ {
				if value[i] == '"' {
					value = strings.TrimSpace(value[i+1:])
					if value != "" && value[0] != ',' {
						return nil, fmt.Errorf("无效的 SASL directive 分隔符")
					}
					rest = strings.TrimPrefix(value, ",")
					closed = true
					break
				}
				if value[i] == '\\' && i+1 < len(value) {
					i++
				}
				field.WriteByte(value[i])
			}
			if !closed {
				return nil, fmt.Errorf("SASL directive 引号未闭合")
			}
			decoded = field.String()
		} else {
			decoded, rest, _ = strings.Cut(value, ",")
			decoded = strings.TrimSpace(decoded)
		}
		if _, exists := values[key]; !exists {
			values[key] = decoded
		}
	}
	return values, nil
}

func containsDigestQOP(value string) bool {
	for _, qop := range strings.Split(value, ",") {
		if strings.TrimSpace(qop) == "auth" {
			return true
		}
	}
	return value == ""
}
