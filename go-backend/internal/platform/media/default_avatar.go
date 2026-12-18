package media

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultAvatarRelativePath 是媒体根目录下默认头像的稳定相对路径。
const DefaultAvatarRelativePath = "avatar/default.png"

//go:embed default_avatar.png
var defaultAvatarPNG []byte

// EnsureDefaultAvatar 在默认头像缺失时原子写入内嵌图片，写入或权限失败直接返回错误。
func EnsureDefaultAvatar(mediaRoot string) error {
	if strings.TrimSpace(mediaRoot) == "" {
		return errors.New("MEDIA_ROOT 不能为空")
	}
	target, err := ResolvePath(mediaRoot, DefaultAvatarRelativePath)
	if err != nil {
		return fmt.Errorf("解析默认头像路径失败: %w", err)
	}
	if info, statErr := os.Stat(target); statErr == nil {
		if info.Mode().IsRegular() {
			return nil
		}
		return fmt.Errorf("默认头像目标不是普通文件: %s", target)
	} else if !os.IsNotExist(statErr) {
		return fmt.Errorf("检查默认头像失败: %w", statErr)
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建默认头像目录失败: %w", err)
	}
	tempFile, err := os.CreateTemp(dir, ".default-avatar-*.tmp")
	if err != nil {
		return fmt.Errorf("创建默认头像临时文件失败: %w", err)
	}
	tempPath := tempFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()
	if _, err := tempFile.Write(defaultAvatarPNG); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("写入默认头像失败: %w", err)
	}
	if err := tempFile.Chmod(0o644); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("设置默认头像权限失败: %w", err)
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return fmt.Errorf("刷新默认头像失败: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		return fmt.Errorf("关闭默认头像临时文件失败: %w", err)
	}
	if err := os.Rename(tempPath, target); err != nil {
		return fmt.Errorf("原子替换默认头像失败: %w", err)
	}
	cleanup = false
	return nil
}
