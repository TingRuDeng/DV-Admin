package media

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const (
	uploadChunkSize = 64 * 1024
	userFileRoot    = "files"
)

var allowedExtensions = map[string]struct{}{
	".png": {}, ".jpg": {}, ".jpeg": {}, ".gif": {}, ".bmp": {}, ".webp": {},
	".pdf": {}, ".doc": {}, ".docx": {}, ".xls": {}, ".xlsx": {}, ".ppt": {}, ".pptx": {}, ".txt": {},
	".zip": {}, ".rar": {}, ".7z": {}, ".tar": {}, ".gz": {},
	".mp3": {}, ".mp4": {}, ".avi": {}, ".mov": {}, ".wmv": {},
}

var avatarExtensions = map[string]struct{}{
	".png": {}, ".jpg": {}, ".jpeg": {}, ".gif": {}, ".bmp": {}, ".webp": {},
}

var (
	ErrInvalidPath       = errors.New("非法的文件路径")
	ErrForbidden         = errors.New("无权删除该文件")
	ErrFileNotFound      = errors.New("文件不存在")
	ErrUnsupported       = errors.New("不支持的文件类型")
	ErrEmptyFileName     = errors.New("文件名不能为空")
	ErrAvatarImageMIME   = errors.New("只能上传图片文件")
	ErrUnsupportedAvatar = errors.New("不支持的图片格式")
)

// FileTooLargeError 携带统一的可读大小上限消息。
type FileTooLargeError struct {
	MaxSize int64
}

func (e *FileTooLargeError) Error() string {
	return "文件大小不能超过 " + FormatFileSize(e.MaxSize)
}

// AllowedFile 判断文件名扩展名是否在通用上传白名单内。
func AllowedFile(filename string) bool {
	extension := strings.ToLower(filepath.Ext(filename))
	if extension == "" {
		return false
	}
	_, ok := allowedExtensions[extension]
	return ok
}

// AvatarExtensionAllowed 判断头像扩展名是否在解码支持范围内。
func AvatarExtensionAllowed(filename string) bool {
	_, ok := avatarExtensions[strings.ToLower(filepath.Ext(filename))]
	return ok
}

// SecureFilename 移除路径与危险字符并限制长度。
func SecureFilename(filename string) string {
	base := filename
	if index := strings.LastIndexAny(base, "/\\"); index >= 0 {
		base = base[index+1:]
	}
	var builder strings.Builder
	for _, char := range base {
		if unicode.IsLetter(char) || unicode.IsDigit(char) || char == '_' || char == '-' || char == '.' {
			builder.WriteRune(char)
		} else {
			builder.WriteRune('_')
		}
	}
	safe := builder.String()
	if safe == "" {
		safe = "upload"
	}
	runes := []rune(safe)
	if len(runes) <= 100 {
		return safe
	}
	extension := filepath.Ext(safe)
	extensionRunes := []rune(extension)
	stemRunes := []rune(strings.TrimSuffix(safe, extension))
	maxStem := 100 - len(extensionRunes)
	if maxStem < 0 {
		maxStem = 0
	}
	if len(stemRunes) > maxStem {
		stemRunes = stemRunes[:maxStem]
	}
	return string(stemRunes) + extension
}

// FormatFileSize 生成与 Python 端一致的可读大小文本。
func FormatFileSize(size int64) string {
	display := float64(size)
	units := []string{"B", "KB", "MB", "GB", "TB"}
	for _, unit := range units {
		if display < 1024.0 {
			return fmt.Sprintf("%.1f %s", display, unit)
		}
		display /= 1024.0
	}
	return fmt.Sprintf("%.1f PB", display)
}

// UserFilesSubdir 返回当前用户的上传隔离目录。
func UserFilesSubdir(userID int32) string {
	return fmt.Sprintf("%s/%d", userFileRoot, userID)
}

// NormalizeRelativePath 校验并规范化媒体相对路径，拒绝目录穿透与绝对路径。
func NormalizeRelativePath(raw string) (string, error) {
	if raw == "" || strings.TrimSpace(raw) != raw {
		return "", ErrInvalidPath
	}
	if strings.Contains(raw, "://") || strings.HasPrefix(raw, "/") || strings.Contains(raw, "\\") {
		return "", ErrInvalidPath
	}
	if strings.ContainsRune(raw, '\x00') {
		return "", ErrInvalidPath
	}
	for _, segment := range strings.Split(raw, "/") {
		if segment == ".." {
			return "", ErrInvalidPath
		}
	}
	normalized := path.Clean(raw)
	if normalized == "." || normalized == "" || normalized == ".." ||
		strings.HasPrefix(normalized, "/") || strings.HasPrefix(normalized, "../") {
		return "", ErrInvalidPath
	}
	for _, segment := range strings.Split(normalized, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", ErrInvalidPath
		}
	}
	return normalized, nil
}

// EnsureUserFileOwner 校验相对路径位于当前用户上传目录内。
func EnsureUserFileOwner(relativePath string, userID int32) error {
	prefix := UserFilesSubdir(userID) + "/"
	if !strings.HasPrefix(relativePath, prefix) || len(relativePath) <= len(prefix) {
		return ErrForbidden
	}
	return nil
}

func withinRoot(root, target string) bool {
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) || filepath.IsAbs(relative) {
		return false
	}
	return true
}

// ResolvePath 将相对路径解析到媒体根目录内，阻止路径穿透。
func ResolvePath(root, relativePath string) (string, error) {
	normalized, err := NormalizeRelativePath(relativePath)
	if err != nil {
		return "", err
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", ErrInvalidPath
	}
	target := filepath.Join(rootAbs, filepath.FromSlash(normalized))
	if !withinRoot(rootAbs, target) {
		return "", ErrInvalidPath
	}
	return target, nil
}

// ResolveExistingPath 在符号链接解析后仍要求目标位于媒体根目录内。
func ResolveExistingPath(root, relativePath string) (string, error) {
	target, err := ResolvePath(root, relativePath)
	if err != nil {
		return "", err
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", ErrInvalidPath
	}
	rootResolved, rootErr := filepath.EvalSymlinks(rootAbs)
	if rootErr != nil {
		rootResolved = rootAbs
	}
	targetResolved, targetErr := filepath.EvalSymlinks(target)
	if targetErr != nil {
		if os.IsNotExist(targetErr) {
			return target, nil
		}
		return "", ErrInvalidPath
	}
	if !withinRoot(rootResolved, targetResolved) {
		return "", ErrInvalidPath
	}
	return targetResolved, nil
}

func randomHex(byteCount int) (string, error) {
	buffer := make([]byte, byteCount)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

// SaveUpload 将上传流有界写入媒体根目录下的临时文件后原子替换到最终路径。
func SaveUpload(
	root string,
	reader io.Reader,
	originalName string,
	subdir string,
	filenamePrefix string,
	maxSize int64,
) (string, error) {
	if strings.TrimSpace(originalName) == "" {
		return "", ErrEmptyFileName
	}
	normalizedDir, err := NormalizeRelativePath(subdir)
	if err != nil {
		return "", err
	}
	secure := SecureFilename(originalName)
	extension := strings.ToLower(filepath.Ext(secure))
	stem := strings.TrimSuffix(secure, filepath.Ext(secure))
	prefix := stem
	if filenamePrefix != "" {
		prefix = SecureFilename(filenamePrefix)
	}
	randomPart, err := randomHex(4)
	if err != nil {
		return "", err
	}
	finalName := fmt.Sprintf("%s_%s_%s%s", prefix, time.Now().Format("20060102150405"), randomPart, extension)
	return SaveNamedUpload(root, reader, normalizedDir, finalName, maxSize)
}

// SaveNamedUpload 使用指定文件名将上传流保存到媒体根目录内。
func SaveNamedUpload(
	root string,
	reader io.Reader,
	subdir string,
	filename string,
	maxSize int64,
) (string, error) {
	normalizedDir, err := NormalizeRelativePath(subdir)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(filename) == "" || strings.ContainsAny(filename, "/\\") ||
		filename == "." || filename == ".." {
		return "", ErrInvalidPath
	}
	if maxSize <= 0 {
		return "", &FileTooLargeError{MaxSize: maxSize}
	}
	saveDir, err := ResolvePath(root, normalizedDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(saveDir, 0o755); err != nil {
		return "", err
	}
	finalPath := filepath.Join(saveDir, filename)
	if !withinRoot(saveDir, finalPath) {
		return "", ErrInvalidPath
	}
	tempSuffix, err := randomHex(4)
	if err != nil {
		return "", err
	}
	tempPath := filepath.Join(saveDir, "."+filename+"."+tempSuffix+".part")
	destination, err := os.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()
	written := int64(0)
	buffer := make([]byte, uploadChunkSize)
	for {
		read, readErr := reader.Read(buffer)
		if read > 0 {
			written += int64(read)
			if written > maxSize {
				_ = destination.Close()
				return "", &FileTooLargeError{MaxSize: maxSize}
			}
			if _, writeErr := destination.Write(buffer[:read]); writeErr != nil {
				_ = destination.Close()
				return "", writeErr
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			_ = destination.Close()
			return "", readErr
		}
	}
	if err := destination.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tempPath, finalPath); err != nil {
		return "", err
	}
	cleanup = false
	return normalizedDir + "/" + filename, nil
}

// StaticHandler 提供只读媒体文件服务，禁止目录访问与根目录逃逸。
type StaticHandler struct {
	root string
}

func NewStaticHandler(root string) http.Handler {
	return &StaticHandler{root: root}
}

func (h *StaticHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		http.NotFound(writer, request)
		return
	}
	const prefix = "/media/"
	if !strings.HasPrefix(request.URL.Path, prefix) {
		http.NotFound(writer, request)
		return
	}
	relativePath := strings.TrimPrefix(request.URL.Path, prefix)
	if relativePath == "" || strings.HasSuffix(relativePath, "/") {
		http.NotFound(writer, request)
		return
	}
	normalized, err := NormalizeRelativePath(relativePath)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	resolved, err := ResolveExistingPath(h.root, normalized)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(writer, request)
		return
	}
	file, err := os.Open(resolved)
	if err != nil {
		http.NotFound(writer, request)
		return
	}
	defer func() { _ = file.Close() }()
	http.ServeContent(writer, request, filepath.Base(resolved), info.ModTime(), file)
}
