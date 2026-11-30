package winutil

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestDecodeConsoleOutput(t *testing.T) {
	// 1. UTF-8 + CRLF + ANSI CSI/OSC 转义清理
	rawUTF8 := []byte("\x1b[32mUsage:\x1b[0m demo [options]\r\n\x1b]0;DemoTitle\x07  --help\t显示帮助\r\n\r\n")
	if got := DecodeConsoleOutput(rawUTF8); got != "Usage: demo [options]\n  --help\t显示帮助" {
		t.Fatalf("UTF-8/ANSI decode mismatch: %q", got)
	}

	// 2. UTF-8 BOM
	rawBOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte("hello\r\nworld")...)
	if got := DecodeConsoleOutput(rawBOM); got != "hello\nworld" {
		t.Fatalf("UTF-8 BOM decode mismatch: %q", got)
	}

	// 3. UTF-16LE BOM（如部分 Windows 原生命令输出）
	var utf16LE bytes.Buffer
	utf16LE.Write([]byte{0xFF, 0xFE})
	for _, r := range "帮助 /?\r\n" {
		_ = binary.Write(&utf16LE, binary.LittleEndian, uint16(r))
	}
	if got := DecodeConsoleOutput(utf16LE.Bytes()); got != "帮助 /?" {
		t.Fatalf("UTF-16LE decode mismatch: %q", got)
	}

	// 4. UTF-16BE BOM
	var utf16BE bytes.Buffer
	utf16BE.Write([]byte{0xFE, 0xFF})
	for _, r := range "Help\n" {
		_ = binary.Write(&utf16BE, binary.BigEndian, uint16(r))
	}
	if got := DecodeConsoleOutput(utf16BE.Bytes()); got != "Help" {
		t.Fatalf("UTF-16BE decode mismatch: %q", got)
	}

	// 5. GB18030 中文编码回退
	gbkBytes, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("用法: app.exe --help\r\n选项: 中文说明"))
	if err != nil {
		t.Fatalf("GB18030 encode failed: %v", err)
	}
	if got := DecodeConsoleOutput(gbkBytes); got != "用法: app.exe --help\n选项: 中文说明" {
		t.Fatalf("GB18030 decode mismatch: %q", got)
	}
}

func TestFormatHelpCommandLineAndLimitedBuffer(t *testing.T) {
	if got := FormatHelpCommandLine(`C:\Tools\node.exe`, "--help"); got != "node.exe --help" {
		t.Fatalf("FormatHelpCommandLine mismatch: %q", got)
	}
	if got := FormatHelpCommandLine(`C:\Tools\tool.exe`, "   "); got != "tool.exe" {
		t.Fatalf("FormatHelpCommandLine empty args mismatch: %q", got)
	}

	buf := newLimitedBuffer(10)
	if n, err := buf.Write([]byte("123456")); err != nil || n != 6 {
		t.Fatalf("first Write failed: n=%d err=%v", n, err)
	}
	if buf.Truncated() {
		t.Fatal("expected Truncated()=false before exceeding cap")
	}
	if n, err := buf.Write([]byte("7890abcdef")); err != nil || n != 10 {
		t.Fatalf("second Write failed: n=%d err=%v", n, err)
	}
	if !buf.Truncated() {
		t.Fatal("expected Truncated()=true after exceeding cap")
	}
	if got := string(buf.Bytes()); got != "1234567890" {
		t.Fatalf("limitedBuffer bytes = %q, want %q", got, "1234567890")
	}
	if got := DecodeConsoleOutput([]byte("a\x00b\rc")); strings.Contains(got, "\x00") || got != "ab\nc" {
		t.Fatalf("DecodeConsoleOutput null/CR cleanup failed: %q", got)
	}
}
