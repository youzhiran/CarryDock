package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONStorageDoesNotPoisonCacheOrWipeOnCorruptRead(t *testing.T) {
	baseDir := t.TempDir()
	store := NewAtBaseDir(baseDir)
	dbPath := store.FilePath()

	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	// 1. 模拟配置文件临时损坏/未写完
	if err := os.WriteFile(dbPath, []byte(`{"install_path": `), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, ok := store.GetString("install_path"); ok || got != "" {
		t.Fatalf("expected empty read on corrupt file, got (%q, %v)", got, ok)
	}
	// Set 不得覆写并清空损坏/不可读的原配置文件
	if err := store.Set("language", "zh_CN"); err == nil {
		t.Fatal("expected Set to fail when existing config cannot be parsed")
	}

	// 2. 文件恢复正常后，下一次读取应自动恢复（不能被之前的失败永久缓存为空 map）
	if err := os.WriteFile(dbPath, []byte(`{"install_path":"D:\\Portable"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := store.GetString("install_path")
	if !ok || got != `D:\Portable` {
		t.Fatalf("expected automatic recovery after transient read failure, got (%q, %v)", got, ok)
	}

	// 3. 恢复后写入新键应保留原 install_path
	if err := store.Set("language", "zh_CN"); err != nil {
		t.Fatalf("Set failed after recovery: %v", err)
	}
	reloaded := NewAtBaseDir(baseDir)
	if v, ok := reloaded.GetString("install_path"); !ok || v != `D:\Portable` {
		t.Fatalf("expected install_path preserved after Set, got (%q, %v)", v, ok)
	}
	if v, ok := reloaded.GetString("language"); !ok || v != "zh_CN" {
		t.Fatalf("expected language persisted, got (%q, %v)", v, ok)
	}
}

func TestJSONStorageRollingBackupsAndAutoRecovery(t *testing.T) {
	baseDir := t.TempDir()
	store := NewAtBaseDir(baseDir)

	// 连续写入 4 次，验证生成 3 份滚动备份 (.bak.1 最新 -> .bak.3 最旧)
	for _, v := range []string{"v1", "v2", "v3", "v4"} {
		if err := store.Set("step", v); err != nil {
			t.Fatalf("Set(%s) failed: %v", v, err)
		}
	}

	baks := store.BackupPaths()
	if len(baks) != DefaultBackupCount {
		t.Fatalf("expected %d rolling backups, got %d (%v)", DefaultBackupCount, len(baks), baks)
	}

	// 验证 .bak.1 为 v3，.bak.3 为 v1
	raw1, err := os.ReadFile(BackupPath(store.FilePath(), 1))
	if err != nil || !strings.Contains(string(raw1), `"v3"`) {
		t.Fatalf("expected .bak.1 to contain v3, got %q (err=%v)", string(raw1), err)
	}
	raw3, err := os.ReadFile(BackupPath(store.FilePath(), 3))
	if err != nil || !strings.Contains(string(raw3), `"v1"`) {
		t.Fatalf("expected .bak.3 to contain v1, got %q (err=%v)", string(raw3), err)
	}

	// 模拟主文件与 .bak.1 同时损坏，应跳过损坏的 .bak.1 自动从 .bak.2 (v2) 恢复
	if err := os.WriteFile(store.FilePath(), []byte(`{"step": `), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(BackupPath(store.FilePath(), 1), []byte(`corrupt-bak-1`), 0o644); err != nil {
		t.Fatal(err)
	}

	fresh := NewAtBaseDir(baseDir)
	got, ok := fresh.GetString("step")
	if !ok || got != "v2" {
		t.Fatalf("expected auto-recovery from .bak.2 (v2), got (%q, %v)", got, ok)
	}

	// 验证已留存 .corrupt.* 现场副本
	entries, err := os.ReadDir(filepath.Dir(store.FilePath()))
	if err != nil {
		t.Fatal(err)
	}
	foundCorruptCopy := false
	for _, ent := range entries {
		if strings.Contains(ent.Name(), ".corrupt.") {
			foundCorruptCopy = true
			break
		}
	}
	if !foundCorruptCopy {
		t.Fatal("expected corrupted config snapshot (.corrupt.*) to be preserved")
	}

	// 显式调用 RecoverFromBackup 应可恢复并返回所用备份路径
	if err := os.WriteFile(store.FilePath(), []byte(`{bad`), 0o644); err != nil {
		t.Fatal(err)
	}
	used, err := fresh.RecoverFromBackup()
	if err != nil || used == "" {
		t.Fatalf("RecoverFromBackup failed: used=%q err=%v", used, err)
	}
}

func TestJSONStorageTypedGettersAndSetBatch(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	store := NewAtDir(dataDir)
	if store.BaseDir() != filepath.Dir(dataDir) {
		t.Fatalf("BaseDir = %q, want %q", store.BaseDir(), filepath.Dir(dataDir))
	}

	if err := store.SetBatch(map[string]any{
		"flag":  true,
		"count": 42,
		"exts":  []string{"exe", "bat"},
		"temp":  "remove-me",
	}); err != nil {
		t.Fatalf("SetBatch failed: %v", err)
	}
	if err := store.Set("temp", nil); err != nil {
		t.Fatalf("Set(nil) delete failed: %v", err)
	}

	reloaded := NewAtDir(dataDir)
	if v, ok := reloaded.GetBool("flag"); !ok || !v {
		t.Fatalf("GetBool = (%v, %v)", v, ok)
	}
	if v, ok := reloaded.GetInt("count"); !ok || v != 42 {
		t.Fatalf("GetInt = (%d, %v)", v, ok)
	}
	if v, ok := reloaded.GetStringSlice("exts"); !ok || len(v) != 2 || v[0] != "exe" || v[1] != "bat" {
		t.Fatalf("GetStringSlice = (%v, %v)", v, ok)
	}
	if _, ok := reloaded.GetRaw("temp"); ok {
		t.Fatal("expected deleted key 'temp' to be absent")
	}
}
