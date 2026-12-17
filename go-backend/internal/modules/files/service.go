package files

import (
	"io"
	"strings"

	"github.com/TingRuDeng/DV-Admin/go-backend/internal/platform/media"
)

type ServiceConfig struct {
	MediaRoot     string
	MaxUploadSize int
}

type Service struct {
	mediaRoot     string
	maxUploadSize int64
}

func NewService(config ServiceConfig) *Service {
	if strings.TrimSpace(config.MediaRoot) == "" {
		config.MediaRoot = "./media"
	}
	if config.MaxUploadSize <= 0 {
		config.MaxUploadSize = 10 * 1024 * 1024
	}
	return &Service{
		mediaRoot:     config.MediaRoot,
		maxUploadSize: int64(config.MaxUploadSize),
	}
}

func (s *Service) MediaRoot() string {
	return s.mediaRoot
}

func (s *Service) MaxUploadSize() int64 {
	return s.maxUploadSize
}

type FileUploadOut struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Path string `json:"path"`
}

func (s *Service) SaveUpload(reader io.Reader, originalName string, userID int32) (string, error) {
	return media.SaveUpload(
		s.mediaRoot,
		reader,
		originalName,
		media.UserFilesSubdir(userID),
		"",
		s.maxUploadSize,
	)
}
