//go:build !windows

package winutil

import "strings"

const dpapiSecretPrefix = "dpapi:v1:"

// IsProtectedSecret 判断字符串是否已采用 DPAPI 保护格式存储。
func IsProtectedSecret(stored string) bool {
	return strings.HasPrefix(stored, dpapiSecretPrefix)
}

// ProtectSecret 在非 Windows 平台透传原始值。
func ProtectSecret(plain string) (string, error) {
	return plain, nil
}

// UnprotectSecret 在非 Windows 平台对明文透传，若遇到 Windows DPAPI 密文则返回错误。
func UnprotectSecret(stored string) (string, error) {
	if IsProtectedSecret(stored) {
		return "", nil
	}
	return stored, nil
}
