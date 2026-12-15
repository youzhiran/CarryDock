package winutil

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

const (
	// DefaultHelpArgs 是查看程序命令行帮助时默认附加的参数。
	DefaultHelpArgs = "--help"
	// DefaultHelpMaxBytes 限制单次帮助输出采集的最大字节数，避免超大输出撑爆内存或 UI。
	DefaultHelpMaxBytes = 256 * 1024
)

// HelpCommandOptions 描述无窗口执行程序帮助命令的配置项。
type HelpCommandOptions struct {
	Args            string
	Env             map[string]string
	InstallDir      string
	PortableDataDir string
	MaxBytes        int
}

// HelpCommandResult 描述执行程序帮助命令后的输出与状态。
type HelpCommandResult struct {
	CommandLine string
	Output      string
	ExitCode    int
	TimedOut    bool
	Canceled    bool
	Truncated   bool
	Duration    time.Duration
	Err         error
}

// limitedBuffer 为并发安全的有界字节缓冲，供子进程 stdout/stderr 共用。
type limitedBuffer struct {
	mu        sync.Mutex
	maxBytes  int
	buf       bytes.Buffer
	truncated bool
}

func newLimitedBuffer(maxBytes int) *limitedBuffer {
	if maxBytes <= 0 {
		maxBytes = DefaultHelpMaxBytes
	}
	return &limitedBuffer{maxBytes: maxBytes}
}

// Write 将输出写入缓冲区并在超出上限时静默丢弃多余内容，避免子进程因管道阻塞异常退出。
func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	remain := b.maxBytes - b.buf.Len()
	if remain > 0 {
		if len(p) <= remain {
			_, _ = b.buf.Write(p)
		} else {
			_, _ = b.buf.Write(p[:remain])
			b.truncated = true
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func (b *limitedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]byte, b.buf.Len())
	copy(out, b.buf.Bytes())
	return out
}

func (b *limitedBuffer) Truncated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.truncated
}

// FormatHelpCommandLine 生成适合展示在界面上的简洁命令文本。
func FormatHelpCommandLine(exePath, args string) string {
	base := filepath.Base(strings.TrimSpace(exePath))
	if base == "" || base == "." {
		base = strings.TrimSpace(exePath)
	}
	trimmedArgs := strings.TrimSpace(args)
	if trimmedArgs == "" {
		return base
	}
	return base + " " + trimmedArgs
}

var (
	ansiCSIPattern = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)
	ansiOSCPattern = regexp.MustCompile(`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	ansiEscPattern = regexp.MustCompile(`\x1b[@-Z\\-_]`)
)

// StripANSI 移除控制台输出中的 ANSI 颜色与光标控制转义序列。
func StripANSI(s string) string {
	if !strings.ContainsRune(s, '\x1b') {
		return s
	}
	s = ansiOSCPattern.ReplaceAllString(s, "")
	s = ansiCSIPattern.ReplaceAllString(s, "")
	s = ansiEscPattern.ReplaceAllString(s, "")
	return s
}

// DecodeConsoleOutput 将子进程控制台原始字节按 BOM / UTF-8 / GB18030 解码并规范化为纯文本。
func DecodeConsoleOutput(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}

	var text string
	switch {
	case len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF:
		text = string(raw[3:])
	case len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE:
		decoded, err := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewDecoder().Bytes(raw[2:])
		if err == nil {
			text = string(decoded)
		} else {
			text = string(raw)
		}
	case len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF:
		decoded, err := unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewDecoder().Bytes(raw[2:])
		if err == nil {
			text = string(decoded)
		} else {
			text = string(raw)
		}
	case utf8.Valid(raw):
		text = string(raw)
	default:
		if decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(raw); err == nil {
			text = string(decoded)
		} else {
			text = string(raw)
		}
	}

	text = strings.ReplaceAll(text, "\x00", "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = StripANSI(text)
	return strings.TrimRight(text, "\n")
}
