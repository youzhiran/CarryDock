//go:build !windows

package winutil

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

const AutoStartSilentFlag = "--silent"

// BuildAutoStartCommand 构造开机自启命令行。
func BuildAutoStartCommand(exePath string, silent bool) string {
	clean := filepath.Clean(strings.TrimSpace(exePath))
	cmd := fmt.Sprintf(`"%s"`, clean)
	if silent {
		cmd += " " + AutoStartSilentFlag
	}
	return cmd
}

// SetAutoStart 非 Windows 平台返回不支持错误。
func SetAutoStart(enabled bool, exePath string, silent bool) error {
	return fmt.Errorf("仅 Windows 平台支持开机自启动: %w", errors.ErrUnsupported)
}

// IsAutoStartEnabled 非 Windows 平台始终返回 false。
func IsAutoStartEnabled() (bool, error) {
	return false, nil
}
