//go:build windows

package winutil

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	windowsRunRegPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValueName  = "CarryDock"
	AutoStartSilentFlag = "--silent"
)

// BuildAutoStartCommand 构造写入 Windows 开机自启注册表的命令行。
func BuildAutoStartCommand(exePath string, silent bool) string {
	clean := filepath.Clean(strings.TrimSpace(exePath))
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	cmd := fmt.Sprintf(`"%s"`, clean)
	if silent {
		cmd += " " + AutoStartSilentFlag
	}
	return cmd
}

// SetAutoStart 写入或移除当前 Windows 用户的开机自启注册表项（HKCU\...\Run\CarryDock）。
func SetAutoStart(enabled bool, exePath string, silent bool) error {
	if !enabled {
		k, err := registry.OpenKey(registry.CURRENT_USER, windowsRunRegPath, registry.SET_VALUE)
		if err != nil {
			if errors.Is(err, registry.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("打开开机自启注册表失败: %w", err)
		}
		defer k.Close()
		if err := k.DeleteValue(autoStartValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("移除开机自启项失败: %w", err)
		}
		return nil
	}

	target := strings.TrimSpace(exePath)
	if target == "" {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("无法确定当前可执行文件路径: %w", err)
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		target = exe
	}
	cmd := BuildAutoStartCommand(target, silent)

	k, _, err := registry.CreateKey(registry.CURRENT_USER, windowsRunRegPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开开机自启注册表失败: %w", err)
	}
	defer k.Close()
	if err := k.SetStringValue(autoStartValueName, cmd); err != nil {
		return fmt.Errorf("写入开机自启项失败: %w", err)
	}
	return nil
}

// IsAutoStartEnabled 查询当前用户开机自启注册表项是否存在。
func IsAutoStartEnabled() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, windowsRunRegPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	defer k.Close()
	val, _, err := k.GetStringValue(autoStartValueName)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return strings.TrimSpace(val) != "", nil
}
