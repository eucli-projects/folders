package control

import "errors"

func ValidateKey(key string) error {
	if len(key) < 16 || len(key) > 256 {
		return errors.New("Key 需要 16–256 位可见 ASCII 字符")
	}
	for _, c := range key {
		if c < '!' || c > '~' {
			return errors.New("Key 不能含空白或非 ASCII 字符")
		}
	}
	return nil
}
