package media

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
)

var testWebPBytes = mustBase64("UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoCAAIAAUAmJaACdLoB+AADsAD+8ut//NgVzXPv9//S4P0uD9Lg/9KQAAA=")

func mustBase64(value string) []byte {
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		panic(err)
	}
	return decoded
}

func encodeTestImage(t *testing.T, format string, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 30, B: 40, A: 255})
		}
	}
	var buffer bytes.Buffer
	var err error
	switch format {
	case "png":
		err = png.Encode(&buffer, img)
	case "jpeg":
		err = jpeg.Encode(&buffer, img, nil)
	case "gif":
		err = gif.Encode(&buffer, img, nil)
	case "bmp":
		err = bmp.Encode(&buffer, img)
	default:
		t.Fatalf("unsupported test format %s", format)
	}
	if err != nil {
		t.Fatalf("encode %s: %v", format, err)
	}
	return buffer.Bytes()
}

func encodeAnimatedGIF(t *testing.T, width, height, frames int) []byte {
	t.Helper()
	animation := &gif.GIF{}
	for index := 0; index < frames; index++ {
		img := image.NewPaletted(image.Rect(0, 0, width, height), []color.Color{
			color.RGBA{R: 200, G: 30, B: 40, A: 255},
			color.White,
		})
		animation.Image = append(animation.Image, img)
		animation.Delay = append(animation.Delay, 1)
	}
	var buffer bytes.Buffer
	if err := gif.EncodeAll(&buffer, animation); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buffer.Bytes()
}

func syntheticGIF(width, height, frames int) []byte {
	var buffer bytes.Buffer
	buffer.WriteString("GIF89a")
	buffer.Write([]byte{
		byte(width), byte(width >> 8),
		byte(height), byte(height >> 8),
		0, 0, 0,
	})
	for index := 0; index < frames; index++ {
		buffer.WriteByte(0x2C)
		buffer.Write([]byte{
			0, 0, 0, 0,
			byte(width), byte(width >> 8),
			byte(height), byte(height >> 8),
			0,
		})
		buffer.Write([]byte{2, 1, 0, 0})
	}
	buffer.WriteByte(0x3B)
	return buffer.Bytes()
}

func TestAllowedFileSecureFilenameAndFormatSize(t *testing.T) {
	for _, name := range []string{"report.pdf", "image.PNG", "archive.tar.gz", "clip.mp4"} {
		if !AllowedFile(name) {
			t.Fatalf("expected %q allowed", name)
		}
	}
	for _, name := range []string{"payload.svg", "noext", "script.exe", ""} {
		if AllowedFile(name) {
			t.Fatalf("expected %q rejected", name)
		}
	}
	if got := SecureFilename("../../evil name?.txt"); got != "evil_name_.txt" {
		t.Fatalf("SecureFilename = %q", got)
	}
	longName := strings.Repeat("a", 120) + ".txt"
	secure := SecureFilename(longName)
	if len([]rune(secure)) > 100 || !strings.HasSuffix(secure, ".txt") {
		t.Fatalf("long secure filename = %q (%d)", secure, len([]rune(secure)))
	}
	if FormatFileSize(4) != "4.0 B" || FormatFileSize(1024) != "1.0 KB" || FormatFileSize(10*1024*1024) != "10.0 MB" {
		t.Fatalf("unexpected format sizes: %s %s %s", FormatFileSize(4), FormatFileSize(1024), FormatFileSize(10*1024*1024))
	}
}

func TestNormalizeRelativePathOwnershipAndResolution(t *testing.T) {
	for _, invalid := range []string{
		"", " ", " /a.txt", "a.txt ", "http://evil/a.txt", "/abs/a.txt",
		"files\\1\\a.txt", "files/1/../a.txt", "../a.txt", "files/1/..",
	} {
		if _, err := NormalizeRelativePath(invalid); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("path %q should be rejected with ErrInvalidPath, got %v", invalid, err)
		}
	}
	normalized, err := NormalizeRelativePath("./files/1//contract.txt")
	if err != nil || normalized != "files/1/contract.txt" {
		t.Fatalf("NormalizeRelativePath = %q, %v", normalized, err)
	}
	if err := EnsureUserFileOwner(normalized, 1); err != nil {
		t.Fatalf("owner check failed: %v", err)
	}
	if err := EnsureUserFileOwner(normalized, 2); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
	root := t.TempDir()
	if _, err := ResolvePath(root, "../escape.txt"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("resolve should reject traversal: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	linkDir := filepath.Join(root, "files", "1")
	if err := os.MkdirAll(linkDir, 0o755); err != nil {
		t.Fatalf("mkdir link dir: %v", err)
	}
	link := filepath.Join(linkDir, "linked.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, err := ResolveExistingPath(root, "files/1/linked.txt"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("symlink escape should be rejected: %v", err)
	}
}

func TestSaveUploadAtomicAndBounded(t *testing.T) {
	root := t.TempDir()
	relativePath, err := SaveUpload(root, strings.NewReader("hello"), "Dir One?.txt", "files/1", "", 100)
	if err != nil {
		t.Fatalf("SaveUpload() error = %v", err)
	}
	if !strings.HasPrefix(relativePath, "files/1/") || !strings.HasSuffix(relativePath, ".txt") {
		t.Fatalf("unexpected relative path: %s", relativePath)
	}
	fullPath, err := ResolvePath(root, relativePath)
	if err != nil {
		t.Fatalf("ResolvePath() error = %v", err)
	}
	content, err := os.ReadFile(fullPath)
	if err != nil || string(content) != "hello" {
		t.Fatalf("saved content = %q, err=%v", string(content), err)
	}
	_, err = SaveUpload(root, strings.NewReader(strings.Repeat("x", 10)), "big.txt", "files/1", "", 4)
	var tooLarge *FileTooLargeError
	if !errors.As(err, &tooLarge) || !strings.Contains(err.Error(), "4.0 B") {
		t.Fatalf("expected FileTooLargeError, got %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(fullPath))
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".part") {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
	if len(entries) != 1 {
		t.Fatalf("unexpected residue after oversized upload: %d entries", len(entries))
	}
}

func TestStaticHandlerServesFilesWithoutDirectoryListingOrEscape(t *testing.T) {
	root := t.TempDir()
	relativePath, err := SaveUpload(root, strings.NewReader("static content"), "doc.txt", "files/1", "", 1024)
	if err != nil {
		t.Fatalf("SaveUpload() error = %v", err)
	}
	handler := NewStaticHandler(root)
	request := httptest.NewRequest(http.MethodGet, "/media/"+relativePath, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.Body.String() != "static content" {
		t.Fatalf("static file response = %d %q", recorder.Code, recorder.Body.String())
	}
	for _, path := range []string{
		"/media/", "/media", "/media/files/", "/media/files/1/",
		"/media/files/1/../1/doc.txt", "/media/../go.mod", "/media/missing.txt",
	} {
		request = httptest.NewRequest(http.MethodGet, path, nil)
		recorder = httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("path %q status = %d, want 404", path, recorder.Code)
		}
	}
	fullPath, err := ResolvePath(root, relativePath)
	if err != nil {
		t.Fatalf("ResolvePath() error = %v", err)
	}
	if _, err := os.Stat(fullPath); err != nil {
		t.Fatalf("served file missing: %v", err)
	}
}

func TestValidateAvatarContentFormatsAndBudgets(t *testing.T) {
	valid := map[string][]byte{
		"a.png":  encodeTestImage(t, "png", 2, 2),
		"a.jpg":  encodeTestImage(t, "jpeg", 2, 2),
		"a.jpeg": encodeTestImage(t, "jpeg", 2, 2),
		"a.gif":  encodeTestImage(t, "gif", 2, 2),
		"a.bmp":  encodeTestImage(t, "bmp", 2, 2),
		"a.webp": testWebPBytes,
	}
	for name, content := range valid {
		if err := ValidateAvatarContent(content, name); err != nil {
			t.Fatalf("valid %s rejected: %v", name, err)
		}
	}
	if err := ValidateAvatarContent(encodeAnimatedGIF(t, 2, 2, 100), "edge.gif"); err != nil {
		t.Fatalf("100 frame GIF rejected: %v", err)
	}
	edgePNG := encodeTestImage(t, "png", 4096, 1)
	if err := ValidateAvatarContent(edgePNG, "edge.png"); err != nil {
		t.Fatalf("4096px edge PNG rejected: %v", err)
	}
	padded := append(append([]byte{}, valid["a.png"]...), bytes.Repeat([]byte("x"), MaxAvatarBytes-len(valid["a.png"]))...)
	if err := ValidateAvatarContent(padded, "padded.png"); err != nil {
		t.Fatalf("2 MiB boundary PNG rejected: %v", err)
	}
	truncated := valid["a.png"][:len(valid["a.png"])/2]
	cases := []struct {
		name    string
		content []byte
		file    string
	}{
		{"empty", nil, "a.png"},
		{"oversize", append(append([]byte{}, valid["a.png"]...), bytes.Repeat([]byte("x"), MaxAvatarBytes)...), "a.png"},
		{"spoof", []byte("not an image"), "spoof.png"},
		{"extension mismatch", valid["a.png"], "mismatch.jpg"},
		{"unsupported extension", valid["a.png"], "a.svg"},
		{"dimension", encodeTestImage(t, "png", 4097, 1), "wide.png"},
		{"truncated", truncated, "broken.png"},
		{"too many frames", encodeAnimatedGIF(t, 2, 2, 101), "frames.gif"},
		{"pixel budget", syntheticGIF(4096, 4096, 2), "pixels.gif"},
	}
	for _, testCase := range cases {
		if err := ValidateAvatarContent(testCase.content, testCase.file); err == nil {
			t.Fatalf("invalid avatar %s should be rejected", testCase.name)
		}
	}
}
