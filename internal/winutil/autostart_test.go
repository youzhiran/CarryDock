package winutil

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildAutoStartCommand(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "CarryDock.exe")
	normal := BuildAutoStartCommand(exe, false)
	if normal != `"`+exe+`"` {
		t.Fatalf("BuildAutoStartCommand(false) = %q, want %q", normal, `"`+exe+`"`)
	}
	silent := BuildAutoStartCommand(exe, true)
	if !strings.HasSuffix(silent, " --silent") || !strings.HasPrefix(silent, `"`+exe+`"`) {
		t.Fatalf("BuildAutoStartCommand(true) = %q", silent)
	}
}
