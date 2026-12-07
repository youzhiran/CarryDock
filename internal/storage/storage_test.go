package storage

import (
	"os"
	"path/filepath"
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
