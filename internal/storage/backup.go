package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"carrydock/internal/logger"
)

// DefaultBackupCount 控制配置文件滚动备份默认保留份数（.bak.1 最新，.bak.3 最旧）。
const DefaultBackupCount = 3

// ErrNoValidBackup 表示未找到任何可解析的有效滚动备份文件。
var ErrNoValidBackup = errors.New("未找到有效的配置备份文件")

// BackupPath 返回指定配置文件第 index 份滚动备份的路径（1 表示最新一份）。
func BackupPath(path string, index int) string {
	return fmt.Sprintf("%s.bak.%d", path, index)
}

// ExistingBackupPaths 返回当前磁盘上存在的滚动备份路径（按从新到旧排序）。
func ExistingBackupPaths(path string, maxBackups int) []string {
	if maxBackups <= 0 {
		maxBackups = DefaultBackupCount
	}
	var out []string
	for i := 1; i <= maxBackups; i++ {
		p := BackupPath(path, i)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// IsValidJSONObject 判断原始字节是否为合法非空 JSON 对象。
func IsValidJSONObject(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	var obj map[string]any
	return json.Unmarshal(trimmed, &obj) == nil && obj != nil
}

// IsValidJSONArray 判断原始字节是否为合法非空 JSON 数组。
func IsValidJSONArray(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	var arr []json.RawMessage
	return json.Unmarshal(trimmed, &arr) == nil
}

// AtomicWriteFile 将数据先写入同目录临时文件再带重试地原子替换目标文件。
func AtomicWriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmpPath := fmt.Sprintf("%s.tmp.%d.%d", path, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	var renameErr error
	for attempt := range storageIOAttempts {
		renameErr = os.Rename(tmpPath, path)
		if renameErr == nil {
			return nil
		}
		if attempt+1 < storageIOAttempts {
			time.Sleep(storageIORetryGap)
		}
	}
	// Windows 上若目标文件仍被短暂占用，回退直接覆写并清理临时文件。
	_ = os.Remove(tmpPath)
	return os.WriteFile(path, data, 0o644)
}

// RotateBackup 在覆盖写入 path 前，将当前磁盘上已存在且校验有效的原文件轮转到 .bak.1 .. .bak.N。
// 若原文件不存在、为空或已损坏（isValid 返回 false），则跳过轮转以保护现有健康备份。
func RotateBackup(path string, maxBackups int, isValid func([]byte) bool) {
	if maxBackups <= 0 {
		maxBackups = DefaultBackupCount
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(bytes.TrimSpace(raw)) == 0 {
		return
	}
	if isValid != nil && !isValid(raw) {
		return
	}

	// 若最新备份与当前内容完全一致则无需重复轮转，避免无意义冲刷历史版本。
	if latest, err := os.ReadFile(BackupPath(path, 1)); err == nil && bytes.Equal(latest, raw) {
		return
	}

	for i := maxBackups; i >= 2; i-- {
		src := BackupPath(path, i-1)
		dst := BackupPath(path, i)
		if _, err := os.Stat(src); err != nil {
			continue
		}
		_ = os.Remove(dst)
		_ = os.Rename(src, dst)
	}
	if err := AtomicWriteFile(BackupPath(path, 1), raw); err != nil {
		logger.Warn("写入配置滚动备份失败 (%s): %v", BackupPath(path, 1), err)
	}
}

// RecoverCorruptFileFromBackups 在主配置文件解析损坏时，按从新到旧顺序查找首个可通过 validate 的滚动备份。
// 找到后先将损坏现场归档为 .corrupt.<timestamp>（便于排障），再将有效备份写回主路径。
func RecoverCorruptFileFromBackups(path string, maxBackups int, validate func([]byte) error) (backupUsed string, recovered []byte, err error) {
	if maxBackups <= 0 {
		maxBackups = DefaultBackupCount
	}
	for i := 1; i <= maxBackups; i++ {
		bakPath := BackupPath(path, i)
		raw, readErr := os.ReadFile(bakPath)
		if readErr != nil || len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		if validate != nil && validate(raw) != nil {
			continue
		}
		// 保留损坏文件副本以便事后排查
		if corruptRaw, cErr := os.ReadFile(path); cErr == nil && len(corruptRaw) > 0 {
			corruptCopy := fmt.Sprintf("%s.corrupt.%s", path, time.Now().Format("20060102-150405"))
			_ = os.WriteFile(corruptCopy, corruptRaw, 0o644)
		}
		if writeErr := AtomicWriteFile(path, raw); writeErr != nil {
			logger.Warn("从备份恢复后写回主配置失败 (%s <- %s): %v", path, bakPath, writeErr)
		}
		logger.Warn("检测到配置文件损坏，已自动从备份恢复: %s <- %s", path, bakPath)
		return bakPath, raw, nil
	}
	return "", nil, ErrNoValidBackup
}
