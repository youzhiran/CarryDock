package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"carrydock/internal/logger"
	"carrydock/internal/winutil"
)

const (
	dataDirName  = "data"
	dbFileName   = "app_data.json"
	lockFileName = "app_data.lock"
)

// JSONStorage 负责读写位于可执行文件旁 data/app_data.json 的持久化配置。
// 同时通过进程内互斥锁与跨进程独占文件锁防止并发覆盖，并采用原子替换写入避免断电损坏。
type JSONStorage struct {
	mu       sync.Mutex
	baseDir  string
	dbPath   string
	lockPath string
	cache    map[string]any
}

var (
	defaultOnce    sync.Once
	defaultStorage *JSONStorage
)

// Default 返回全局默认存储实例（数据目录位于当前可执行文件同级 data/ 下）。
func Default() *JSONStorage {
	defaultOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			exe = "."
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		baseDir := filepath.Clean(filepath.Dir(exe))
		if abs, absErr := filepath.Abs(baseDir); absErr == nil {
			baseDir = abs
		}
		defaultStorage = NewAtBaseDir(baseDir)
	})
	return defaultStorage
}

// NewAtDir 在指定数据目录创建 JSONStorage 实例（便于单元测试隔离）。
func NewAtDir(dataDir string) *JSONStorage {
	cleanDataDir := filepath.Clean(strings.TrimSpace(dataDir))
	if abs, err := filepath.Abs(cleanDataDir); err == nil {
		cleanDataDir = abs
	}
	baseDir := cleanDataDir
	if strings.EqualFold(filepath.Base(cleanDataDir), dataDirName) {
		baseDir = filepath.Dir(cleanDataDir)
	}
	return &JSONStorage{
		baseDir:  baseDir,
		dbPath:   filepath.Join(cleanDataDir, dbFileName),
		lockPath: filepath.Join(cleanDataDir, lockFileName),
	}
}

// NewAtBaseDir 在指定程序根目录创建 JSONStorage 实例，数据目录固定位于 <baseDir>/data 下。
func NewAtBaseDir(baseDir string) *JSONStorage {
	cleanBase := filepath.Clean(strings.TrimSpace(baseDir))
	if abs, err := filepath.Abs(cleanBase); err == nil {
		cleanBase = abs
	}
	dataDir := filepath.Join(cleanBase, dataDirName)
	return &JSONStorage{
		baseDir:  cleanBase,
		dbPath:   filepath.Join(dataDir, dbFileName),
		lockPath: filepath.Join(dataDir, lockFileName),
	}
}

// BaseDir 返回当前存储锚定的程序根目录（即 CarryDock.exe 所在目录）。
func (s *JSONStorage) BaseDir() string {
	return s.baseDir
}

// FilePath 返回 app_data.json 的绝对路径。
func (s *JSONStorage) FilePath() string {
	return s.dbPath
}

const (
	storageIOAttempts = 5
	storageIORetryGap = 40 * time.Millisecond
)

func readFileWithRetry(path string) ([]byte, error) {
	var lastErr error
	for attempt := range storageIOAttempts {
		raw, err := os.ReadFile(path)
		if err == nil {
			if len(bytes.TrimSpace(raw)) == 0 && attempt+1 < storageIOAttempts {
				// 避免撞上另一进程非原子回退写入瞬间的空文件窗口
				time.Sleep(storageIORetryGap)
				continue
			}
			return raw, nil
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		lastErr = err
		if attempt+1 < storageIOAttempts {
			time.Sleep(storageIORetryGap)
		}
	}
	return nil, lastErr
}

// readFromDiskLocked 从磁盘读取配置；仅在文件合法不存在、解析成功或从滚动备份自动恢复时返回 nil 错误，
// 避免临时占用/读取失败导致空配置污染内存缓存或覆写原配置文件。
func (s *JSONStorage) readFromDiskLocked() (map[string]any, error) {
	raw, err := readFileWithRetry(s.dbPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return map[string]any{}, nil
	}
	data := map[string]any{}
	if err := json.Unmarshal(raw, &data); err != nil {
		// 主配置损坏且存在健康滚动备份时，自动从最新有效备份恢复并保留损坏现场。
		_, recovered, recErr := RecoverCorruptFileFromBackups(s.dbPath, DefaultBackupCount, func(b []byte) error {
			var probe map[string]any
			if uErr := json.Unmarshal(b, &probe); uErr != nil {
				return uErr
			}
			if probe == nil {
				return errors.New("empty json object")
			}
			return nil
		})
		if recErr != nil {
			return nil, err
		}
		data = map[string]any{}
		if uErr := json.Unmarshal(recovered, &data); uErr != nil {
			return nil, err
		}
		if data == nil {
			data = map[string]any{}
		}
		return data, nil
	}
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}

func (s *JSONStorage) readLocked(forceReload bool) map[string]any {
	if s.cache != nil && !forceReload {
		return s.cache
	}
	data, err := s.readFromDiskLocked()
	if err != nil {
		logger.Error("读取配置文件失败 (%s): %v", s.dbPath, err)
		if s.cache != nil {
			return s.cache
		}
		// 读取失败时不将空 map 写入 s.cache，确保后续读取可以自动重试恢复
		return map[string]any{}
	}
	s.cache = data
	return s.cache
}

func (s *JSONStorage) writeLocked(data map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(s.dbPath), 0o755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	// 覆盖前先轮转当前有效配置到 .bak.1 .. .bak.3，避免极端情况下损坏且无历史可恢复。
	RotateBackup(s.dbPath, DefaultBackupCount, IsValidJSONObject)
	if err := AtomicWriteFile(s.dbPath, encoded); err != nil {
		return err
	}
	s.cache = data
	return nil
}

// BackupPaths 返回当前存在的配置滚动备份路径（从新到旧）。
func (s *JSONStorage) BackupPaths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ExistingBackupPaths(s.dbPath, DefaultBackupCount)
}

// RecoverFromBackup 显式尝试从最新有效滚动备份恢复主配置文件。
func (s *JSONStorage) RecoverFromBackup() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var used string
	err := winutil.WithFileLock(s.lockPath, func() error {
		bakPath, recovered, recErr := RecoverCorruptFileFromBackups(s.dbPath, DefaultBackupCount, func(b []byte) error {
			var probe map[string]any
			if uErr := json.Unmarshal(b, &probe); uErr != nil {
				return uErr
			}
			if probe == nil {
				return errors.New("empty json object")
			}
			return nil
		})
		if recErr != nil {
			return recErr
		}
		var data map[string]any
		if uErr := json.Unmarshal(recovered, &data); uErr != nil {
			return uErr
		}
		s.cache = data
		used = bakPath
		return nil
	})
	return used, err
}

// GetRaw 读取指定键的原始值。
func (s *JSONStorage) GetRaw(key string) (any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data := s.readLocked(false)
	v, ok := data[key]
	return v, ok
}

// GetString 读取字符串配置。
func (s *JSONStorage) GetString(key string) (string, bool) {
	v, ok := s.GetRaw(key)
	if !ok || v == nil {
		return "", false
	}
	str, ok := v.(string)
	return str, ok
}

// GetBool 读取布尔配置。
func (s *JSONStorage) GetBool(key string) (bool, bool) {
	v, ok := s.GetRaw(key)
	if !ok || v == nil {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

// GetInt 读取整型配置（兼容 JSON float64）。
func (s *JSONStorage) GetInt(key string) (int, bool) {
	v, ok := s.GetRaw(key)
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

// GetStringSlice 读取字符串数组配置。
func (s *JSONStorage) GetStringSlice(key string) ([]string, bool) {
	v, ok := s.GetRaw(key)
	if !ok || v == nil {
		return nil, false
	}
	switch arr := v.(type) {
	case []string:
		cp := make([]string, len(arr))
		copy(cp, arr)
		return cp, true
	case []any:
		res := make([]string, 0, len(arr))
		for _, item := range arr {
			if str, ok := item.(string); ok {
				res = append(res, str)
			}
		}
		return res, true
	default:
		return nil, false
	}
}

// Set 在跨进程文件锁保护下更新单个键值。
func (s *JSONStorage) Set(key string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return winutil.WithFileLock(s.lockPath, func() error {
		data, err := s.readFromDiskLocked()
		if err != nil {
			return fmt.Errorf("读取配置文件失败，已取消写入以免覆盖原配置: %w", err)
		}
		if value == nil {
			delete(data, key)
		} else {
			data[key] = value
		}
		return s.writeLocked(data)
	})
}

// SetBatch 在单次加锁与落盘中批量更新多个键值。
func (s *JSONStorage) SetBatch(updates map[string]any) error {
	if len(updates) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	return winutil.WithFileLock(s.lockPath, func() error {
		data, err := s.readFromDiskLocked()
		if err != nil {
			return fmt.Errorf("读取配置文件失败，已取消写入以免覆盖原配置: %w", err)
		}
		for k, v := range updates {
			if v == nil {
				delete(data, k)
			} else {
				data[k] = v
			}
		}
		return s.writeLocked(data)
	})
}
