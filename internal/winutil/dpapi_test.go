package winutil

import (
	"runtime"
	"strings"
	"testing"
)

func TestProtectAndUnprotectSecretRoundtrip(t *testing.T) {
	const secret = "ghp_carrydock_test_token_1234567890"

	protected, err := ProtectSecret(secret)
	if err != nil {
		t.Fatalf("ProtectSecret failed: %v", err)
	}
	if runtime.GOOS == "windows" {
		if !IsProtectedSecret(protected) {
			t.Fatalf("expected protected secret to carry dpapi prefix, got %q", protected)
		}
		if strings.Contains(protected, secret) {
			t.Fatalf("protected secret must not contain plaintext token")
		}
	}

	plain, err := UnprotectSecret(protected)
	if err != nil {
		t.Fatalf("UnprotectSecret failed: %v", err)
	}
	if plain != secret {
		t.Fatalf("UnprotectSecret = %q, want %q", plain, secret)
	}

	// 空字符串与历史明文兼容透传
	if empty, err := ProtectSecret(""); err != nil || empty != "" {
		t.Fatalf("ProtectSecret('') = (%q, %v)", empty, err)
	}
	if legacy, err := UnprotectSecret("ghp_legacy_plaintext"); err != nil || legacy != "ghp_legacy_plaintext" {
		t.Fatalf("UnprotectSecret(legacy) = (%q, %v)", legacy, err)
	}

	// 损坏密文在 Windows 上应返回错误
	if runtime.GOOS == "windows" {
		if _, err := UnprotectSecret("dpapi:v1:not-valid-base64!!!"); err == nil {
			t.Fatal("expected error for invalid base64 DPAPI payload")
		}
		if _, err := UnprotectSecret("dpapi:v1:AQIDBAUGBwg="); err == nil {
			t.Fatal("expected error for corrupted DPAPI ciphertext")
		}
	}
}
