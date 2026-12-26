//go:build windows

package winutil

import (
	"encoding/base64"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const dpapiSecretPrefix = "dpapi:v1:"

var dpapiEntropy = []byte("CarryDock.Secret.v1")

// IsProtectedSecret 判断字符串是否已采用 DPAPI 保护格式存储。
func IsProtectedSecret(stored string) bool {
	return strings.HasPrefix(stored, dpapiSecretPrefix)
}

// ProtectSecret 使用当前 Windows 用户的 DPAPI（CryptProtectData）加密敏感字符串，
// 返回带前缀的 Base64 密文，防止配置文件明文泄露令牌。
func ProtectSecret(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	inBytes := []byte(plain)
	inBlob := windows.DataBlob{
		Size: uint32(len(inBytes)),
		Data: &inBytes[0],
	}
	entropyBlob := windows.DataBlob{
		Size: uint32(len(dpapiEntropy)),
		Data: &dpapiEntropy[0],
	}
	var outBlob windows.DataBlob
	err := windows.CryptProtectData(
		&inBlob,
		nil,
		&entropyBlob,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&outBlob,
	)
	if err != nil {
		return "", fmt.Errorf("DPAPI 加密失败: %w", err)
	}
	defer func() {
		if outBlob.Data != nil {
			_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))
		}
	}()

	cipher := unsafe.Slice(outBlob.Data, outBlob.Size)
	return dpapiSecretPrefix + base64.StdEncoding.EncodeToString(cipher), nil
}

// UnprotectSecret 解密 ProtectSecret 生成的 DPAPI 密文；对历史明文值直接透传保持兼容。
func UnprotectSecret(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if !IsProtectedSecret(stored) {
		return stored, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, dpapiSecretPrefix))
	if err != nil || len(raw) == 0 {
		return "", fmt.Errorf("DPAPI 密文格式无效")
	}
	inBlob := windows.DataBlob{
		Size: uint32(len(raw)),
		Data: &raw[0],
	}
	entropyBlob := windows.DataBlob{
		Size: uint32(len(dpapiEntropy)),
		Data: &dpapiEntropy[0],
	}
	var outBlob windows.DataBlob
	err = windows.CryptUnprotectData(
		&inBlob,
		nil,
		&entropyBlob,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&outBlob,
	)
	if err != nil {
		return "", fmt.Errorf("DPAPI 解密失败: %w", err)
	}
	defer func() {
		if outBlob.Data != nil {
			_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(outBlob.Data)))
		}
	}()

	plain := unsafe.Slice(outBlob.Data, outBlob.Size)
	return string(plain), nil
}
