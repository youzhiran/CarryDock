package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectFormatAndCompoundExtensions(t *testing.T) {
	cases := []struct {
		name     string
		wantFmt  Format
		wantExt  string
		wantBase string
	}{
		{"tool.zip", FormatZip, ".zip", "tool"},
		{"tool.tar.gz", FormatTarGz, ".tar.gz", "tool"},
		{"tool.tgz", FormatTarGz, ".tgz", "tool"},
		{"tool.tar.bz2", FormatTarBz2, ".tar.bz2", "tool"},
		{"tool.tar.xz", FormatTarXz, ".tar.xz", "tool"},
		{"tool.tar", FormatTar, ".tar", "tool"},
		{"tool.gz", FormatGz, ".gz", "tool"},
		{"tool.bz2", FormatBz2, ".bz2", "tool"},
		{"tool.xz", FormatXz, ".xz", "tool"},
		{"tool.rar", FormatRar, ".rar", "tool"},
		{"tool.7z", FormatSevenZip, ".7z", "tool"},
		{"readme.txt", FormatUnknown, ".txt", "readme"},
	}

	for _, tc := range cases {
		if got := DetectFormat(tc.name); got != tc.wantFmt {
			t.Errorf("DetectFormat(%q) = %v, want %v", tc.name, got, tc.wantFmt)
		}
		if got := CompoundExtension(tc.name); got != tc.wantExt {
			t.Errorf("CompoundExtension(%q) = %q, want %q", tc.name, got, tc.wantExt)
		}
		if got := StripArchiveExtension(tc.name); got != tc.wantBase {
			t.Errorf("StripArchiveExtension(%q) = %q, want %q", tc.name, got, tc.wantBase)
		}
	}
}

func TestSafeJoinPreventsZipSlip(t *testing.T) {
	root := t.TempDir()

	if _, ok := SafeJoin(root, "../evil.exe"); ok {
		t.Fatal("expected ../evil.exe to be rejected")
	}
	if _, ok := SafeJoin(root, "a/../../evil.exe"); ok {
		t.Fatal("expected a/../../evil.exe to be rejected")
	}
	p, ok := SafeJoin(root, "./sub/app.exe")
	if !ok {
		t.Fatal("expected ./sub/app.exe to be accepted")
	}
	if want := filepath.Join(root, "sub", "app.exe"); p != want {
		t.Fatalf("SafeJoin got %q, want %q", p, want)
	}
}

func TestZipCreateAndExtractRoundtrip(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "示例软件")
	if err := os.MkdirAll(filepath.Join(srcDir, "子目录"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "子目录", "hello.txt"), []byte("carrydock"), 0o644); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(tmp, "out.zip")
	if err := CreateZipFromDirectory(srcDir, zipPath); err != nil {
		t.Fatalf("CreateZipFromDirectory failed: %v", err)
	}

	destDir := filepath.Join(tmp, "extracted")
	if err := Extract(zipPath, destDir, FormatZip); err != nil {
		t.Fatalf("Extract zip failed: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(destDir, "示例软件", "子目录", "hello.txt"))
	if err != nil {
		t.Fatalf("expected extracted file: %v", err)
	}
	if string(got) != "carrydock" {
		t.Fatalf("content = %q, want carrydock", string(got))
	}
}

func TestExtractTarGz(t *testing.T) {
	tmp := t.TempDir()
	tgzPath := filepath.Join(tmp, "demo.tar.gz")

	f, err := os.Create(tgzPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	payload := []byte("echo hi")
	if err := tw.WriteHeader(&tar.Header{Name: "demo/run.bat", Mode: 0o644, Size: int64(len(payload))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(payload); err != nil {
		t.Fatal(err)
	}
	_ = tw.Close()
	_ = gw.Close()
	_ = f.Close()

	dest := filepath.Join(tmp, "out")
	if err := Extract(tgzPath, dest, FormatTarGz); err != nil {
		t.Fatalf("Extract tar.gz failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "demo", "run.bat")); err != nil {
		t.Fatalf("expected extracted file demo/run.bat: %v", err)
	}
}

func TestExtractZipLimitsAndSymlinkSkip(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "limits.zip")

	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)

	// 1. 符号链接条目应被安全跳过
	symHdr := &zip.FileHeader{Name: "app/link.exe"}
	symHdr.SetMode(os.ModeSymlink | 0o777)
	wSym, err := zw.CreateHeader(symHdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = wSym.Write([]byte("../outside.exe"))

	// 2. 两个正常文件，每个 100 字节
	for _, name := range []string{"app/a.bin", "app/b.bin"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(bytes.Repeat([]byte("A"), 100))
	}
	_ = zw.Close()
	_ = f.Close()

	// 正常放宽限制：跳过符号链接，两个文件成功解压
	okDest := filepath.Join(tmp, "ok")
	if err := ExtractWithContext(context.Background(), zipPath, okDest, FormatZip, ExtractLimits{
		MaxTotalBytes: 1024,
		MaxFileBytes:  512,
		MaxFiles:      10,
	}); err != nil {
		t.Fatalf("ExtractWithContext(ok) failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(okDest, "app", "link.exe")); !os.IsNotExist(err) {
		t.Fatalf("expected symlink entry to be skipped, stat err=%v", err)
	}

	// 单文件大小超限：返回错误并清理半成品文件
	fileLimitDest := filepath.Join(tmp, "file-limit")
	if err := ExtractWithContext(context.Background(), zipPath, fileLimitDest, FormatZip, ExtractLimits{
		MaxTotalBytes: 1024,
		MaxFileBytes:  50,
		MaxFiles:      10,
	}); err == nil {
		t.Fatal("expected error when single file exceeds MaxFileBytes")
	}
	if _, err := os.Stat(filepath.Join(fileLimitDest, "app", "a.bin")); !os.IsNotExist(err) {
		t.Fatalf("expected oversized partial file to be removed, stat err=%v", err)
	}

	// 总大小超限：第 2 个文件触顶中止
	totalLimitDest := filepath.Join(tmp, "total-limit")
	if err := ExtractWithContext(context.Background(), zipPath, totalLimitDest, FormatZip, ExtractLimits{
		MaxTotalBytes: 150,
		MaxFileBytes:  120,
		MaxFiles:      10,
	}); err == nil {
		t.Fatal("expected error when archive exceeds MaxTotalBytes")
	}

	// 文件数超限
	countLimitDest := filepath.Join(tmp, "count-limit")
	if err := ExtractWithContext(context.Background(), zipPath, countLimitDest, FormatZip, ExtractLimits{
		MaxTotalBytes: 1024,
		MaxFileBytes:  512,
		MaxFiles:      1,
	}); err == nil {
		t.Fatal("expected error when file count exceeds MaxFiles")
	}

	// 已取消 context 应立即中止
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ExtractWithContext(cancelledCtx, zipPath, filepath.Join(tmp, "canceled"), FormatZip, DefaultExtractLimits()); err == nil {
		t.Fatal("expected error on cancelled context")
	}
}

func TestExtractSingleGzAndTarSecurity(t *testing.T) {
	tmp := t.TempDir()

	// 1. 单文件 .gz 解压与超限保护
	gzPath := filepath.Join(tmp, "tool.exe.gz")
	f, err := os.Create(gzPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	_, _ = gw.Write(bytes.Repeat([]byte("Z"), 200))
	_ = gw.Close()
	_ = f.Close()

	if err := ExtractWithContext(context.Background(), gzPath, filepath.Join(tmp, "gz-over"), FormatGz, ExtractLimits{
		MaxTotalBytes: 100,
		MaxFileBytes:  100,
	}); err == nil {
		t.Fatal("expected single gz exceeding limit to fail")
	}

	gzOk := filepath.Join(tmp, "gz-ok")
	if err := Extract(gzPath, gzOk, FormatGz); err != nil {
		t.Fatalf("Extract(gz) failed: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(gzOk, "tool.exe")); err != nil || len(data) != 200 {
		t.Fatalf("unexpected gz output: len=%d err=%v", len(data), err)
	}

	// 2. TAR 符号链接与路径穿越跳过
	tarPath := filepath.Join(tmp, "sec.tar")
	tf, err := os.Create(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(tf)
	_ = tw.WriteHeader(&tar.Header{Name: "../escape.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 3})
	_, _ = tw.Write([]byte("bad"))
	_ = tw.WriteHeader(&tar.Header{Name: "safe/sym", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	_ = tw.WriteHeader(&tar.Header{Name: "safe/ok.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2})
	_, _ = tw.Write([]byte("ok"))
	_ = tw.Close()
	_ = tf.Close()

	tarDest := filepath.Join(tmp, "tar-out")
	if err := Extract(tarPath, tarDest, FormatTar); err != nil {
		t.Fatalf("Extract(tar) failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tarDest, "safe", "ok.txt")); err != nil {
		t.Fatalf("expected safe/ok.txt extracted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tarDest, "safe", "sym")); !os.IsNotExist(err) {
		t.Fatalf("expected tar symlink skipped")
	}
	if _, err := os.Stat(filepath.Join(tmp, "escape.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected tar zip-slip entry skipped")
	}
}

func TestBuild7zExtractArgsProtectsSpecialFilenames(t *testing.T) {
	args, err := build7zExtractArgs("@listfile.7z", "-weird-dest")
	if err != nil {
		t.Fatalf("build7zExtractArgs failed: %v", err)
	}
	if len(args) != 5 || args[0] != "x" || args[1] != "-y" || !strings.HasPrefix(args[2], "-o") || args[3] != "--" {
		t.Fatalf("unexpected 7z args: %#v", args)
	}
	if !filepath.IsAbs(args[4]) {
		t.Fatalf("expected archive arg to be absolute path, got %q", args[4])
	}
}
