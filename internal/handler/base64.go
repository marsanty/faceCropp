package handler

import "encoding/base64"

// stdBase64Decode 标准库 base64 解码，自动兼容标准/URL safe/有/无 padding
func stdBase64Decode(s string) ([]byte, error) {
	// 尝试标准 base64
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	// 尝试 URL safe
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	// 尝试无 padding
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawURLEncoding.DecodeString(s)
}
