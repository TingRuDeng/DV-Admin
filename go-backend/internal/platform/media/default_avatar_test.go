package media

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureDefaultAvatarMatchesDjangoAssetAndDoesNotOverwrite(t *testing.T) {
	root := t.TempDir()
	if err := EnsureDefaultAvatar(root); err != nil {
		t.Fatalf("EnsureDefaultAvatar() error = %v", err)
	}
	written, err := os.ReadFile(filepath.Join(root, "avatar", "default.png"))
	if err != nil {
		t.Fatalf("read default avatar: %v", err)
	}
	djangoAsset, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "backend", "drf_admin", "media", "avatar", "default.png"))
	if err != nil {
		t.Fatalf("read Django default avatar: %v", err)
	}
	if !bytes.Equal(written, djangoAsset) {
		t.Fatal("embedded default avatar must be byte-identical to Django asset")
	}
	if err := os.WriteFile(filepath.Join(root, "avatar", "default.png"), []byte("custom-avatar"), 0o644); err != nil {
		t.Fatalf("overwrite avatar: %v", err)
	}
	if err := EnsureDefaultAvatar(root); err != nil {
		t.Fatalf("EnsureDefaultAvatar existing file error = %v", err)
	}
	preserved, err := os.ReadFile(filepath.Join(root, "avatar", "default.png"))
	if err != nil || string(preserved) != "custom-avatar" {
		t.Fatalf("existing avatar was overwritten: %q err=%v", string(preserved), err)
	}
}

func TestEnsureDefaultAvatarFailsClosedOnInvalidRoot(t *testing.T) {
	if err := EnsureDefaultAvatar("   "); err == nil {
		t.Fatal("blank media root must fail")
	}
	rootFile := filepath.Join(t.TempDir(), "media-file")
	if err := os.WriteFile(rootFile, []byte("not-a-directory"), 0o644); err != nil {
		t.Fatalf("write root file: %v", err)
	}
	if err := EnsureDefaultAvatar(rootFile); err == nil {
		t.Fatal("media root that is a regular file must fail")
	}
}
