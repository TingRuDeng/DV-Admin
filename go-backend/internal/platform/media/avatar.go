package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

const (
	MaxAvatarBytes     = 2 * 1024 * 1024
	MaxAvatarDimension = 4096
	MaxAvatarFrames    = 100
	MaxAvatarPixels    = 32_000_000
)

var avatarFormatByExtension = map[string]string{
	".png":  "png",
	".jpg":  "jpeg",
	".jpeg": "jpeg",
	".gif":  "gif",
	".bmp":  "bmp",
	".webp": "webp",
}

// AvatarValidationError 保留跨端一致的英文头像校验消息。
type AvatarValidationError struct {
	Message string
}

func (e *AvatarValidationError) Error() string {
	return e.Message
}

func avatarError(message string) error {
	return &AvatarValidationError{Message: message}
}

// ValidateAvatarContent 在落盘前按扩展名匹配实际格式并执行完整解码预算校验。
func ValidateAvatarContent(content []byte, filename string) error {
	if len(content) < 1 || len(content) > MaxAvatarBytes {
		return avatarError("Avatar size must be between 1 byte and 2 MiB")
	}
	extension := strings.ToLower(filepath.Ext(filename))
	expectedFormat, ok := avatarFormatByExtension[extension]
	if !ok {
		return avatarError("Unsupported image extension")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return avatarError("Image is damaged or exceeds the decoding budget")
	}
	if format != expectedFormat {
		return avatarError("Image content does not match its extension")
	}
	if config.Width <= 0 || config.Height <= 0 ||
		config.Width > MaxAvatarDimension || config.Height > MaxAvatarDimension {
		return avatarError("Avatar dimensions exceed 4096 pixels")
	}
	if expectedFormat == "gif" {
		if err := validateGIFBudget(content); err != nil {
			return err
		}
		frames, err := gif.DecodeAll(bytes.NewReader(content))
		if err != nil {
			return avatarError("Image is damaged or exceeds the decoding budget")
		}
		if len(frames.Image) == 0 {
			return avatarError("Image is damaged or exceeds the decoding budget")
		}
		if len(frames.Image) > MaxAvatarFrames {
			return avatarError("Avatar exceeds 100 frames")
		}
		pixels := int64(0)
		for _, frame := range frames.Image {
			bounds := frame.Bounds()
			width, height := bounds.Dx(), bounds.Dy()
			if width <= 0 || height <= 0 ||
				width > MaxAvatarDimension || height > MaxAvatarDimension {
				return avatarError("Avatar dimensions exceed 4096 pixels")
			}
			pixels += int64(width) * int64(height)
			if pixels > MaxAvatarPixels {
				return avatarError("Avatar exceeds 32 million decoded pixels")
			}
		}
		return nil
	}
	decoded, decodedFormat, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return avatarError("Image is damaged or exceeds the decoding budget")
	}
	if decodedFormat != expectedFormat {
		return avatarError("Image content does not match its extension")
	}
	bounds := decoded.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 ||
		width > MaxAvatarDimension || height > MaxAvatarDimension {
		return avatarError("Avatar dimensions exceed 4096 pixels")
	}
	if int64(width)*int64(height) > MaxAvatarPixels {
		return avatarError("Avatar exceeds 32 million decoded pixels")
	}
	return nil
}

func validateGIFBudget(content []byte) error {
	if len(content) < 13 {
		return avatarError("Image is damaged or exceeds the decoding budget")
	}
	header := string(content[:6])
	if header != "GIF87a" && header != "GIF89a" {
		return avatarError("Image is damaged or exceeds the decoding budget")
	}
	logicalWidth := int(binary.LittleEndian.Uint16(content[6:8]))
	logicalHeight := int(binary.LittleEndian.Uint16(content[8:10]))
	if logicalWidth <= 0 || logicalHeight <= 0 ||
		logicalWidth > MaxAvatarDimension || logicalHeight > MaxAvatarDimension {
		return avatarError("Avatar dimensions exceed 4096 pixels")
	}
	offset := 13
	packed := content[10]
	if packed&0x80 != 0 {
		tableSize := 3 * (1 << ((packed & 0x07) + 1))
		offset += tableSize
	}
	frames := 0
	pixels := int64(0)
	for {
		if offset >= len(content) {
			return avatarError("Image is damaged or exceeds the decoding budget")
		}
		block := content[offset]
		offset++
		switch block {
		case 0x3B:
			if frames == 0 {
				return avatarError("Image is damaged or exceeds the decoding budget")
			}
			return nil
		case 0x21:
			if offset >= len(content) {
				return avatarError("Image is damaged or exceeds the decoding budget")
			}
			offset++
			var ok bool
			offset, ok = skipGIFSubBlocks(content, offset)
			if !ok {
				return avatarError("Image is damaged or exceeds the decoding budget")
			}
		case 0x2C:
			if offset+9 > len(content) {
				return avatarError("Image is damaged or exceeds the decoding budget")
			}
			width := int(binary.LittleEndian.Uint16(content[offset+4 : offset+6]))
			height := int(binary.LittleEndian.Uint16(content[offset+6 : offset+8]))
			framePacked := content[offset+8]
			offset += 9
			if width <= 0 || height <= 0 {
				return avatarError("Image is damaged or exceeds the decoding budget")
			}
			if width > MaxAvatarDimension || height > MaxAvatarDimension {
				return avatarError("Avatar dimensions exceed 4096 pixels")
			}
			frames++
			if frames > MaxAvatarFrames {
				return avatarError("Avatar exceeds 100 frames")
			}
			pixels += int64(width) * int64(height)
			if pixels > MaxAvatarPixels {
				return avatarError("Avatar exceeds 32 million decoded pixels")
			}
			if framePacked&0x80 != 0 {
				tableSize := 3 * (1 << ((framePacked & 0x07) + 1))
				offset += tableSize
			}
			if offset >= len(content) {
				return avatarError("Image is damaged or exceeds the decoding budget")
			}
			offset++
			var ok bool
			offset, ok = skipGIFSubBlocks(content, offset)
			if !ok {
				return avatarError("Image is damaged or exceeds the decoding budget")
			}
		default:
			return avatarError("Image is damaged or exceeds the decoding budget")
		}
	}
}

func skipGIFSubBlocks(content []byte, offset int) (int, bool) {
	for {
		if offset >= len(content) {
			return offset, false
		}
		size := int(content[offset])
		offset++
		if size == 0 {
			return offset, true
		}
		if offset+size > len(content) {
			return offset, false
		}
		offset += size
	}
}
