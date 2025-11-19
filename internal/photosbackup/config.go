package photosbackup

import (
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config holds configuration for the backup utility.
type Config struct {
	S3Bucket             string   `yaml:"s3_bucket"`
	PhotosLibrary        string   `yaml:"photos_library_path"`
	LastUploadFile       string   `yaml:"last_upload_file"`
	S3KeyFormat          string   `yaml:"s3_key_format"`   // e.g. "{year}/{zip}"
	LogLevel             string   `yaml:"log_level"`       // e.g. "info", "warn", "error"
	Region               string   `yaml:"region"`          // AWS region
	TestModeLimit        int      `yaml:"test_mode_limit"` // Number of files to process in test mode
	StorageClass         string   `yaml:"storage_class"`   // S3 storage class: STANDARD, GLACIER, etc.
	AllowedExtensions    []string `yaml:"allowed_extensions"`
	MaxConcurrentUploads int      `yaml:"max_concurrent_uploads"`
	ZipBufferSizeMB      int      `yaml:"zip_buffer_size_mb"` // Buffer size for zip operations in MB
}

// LoadConfig loads the YAML config file.
func LoadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// GetLastUploadTime returns the last upload time from the given file.
func GetLastUploadTime(path string) time.Time {
	b, err := os.ReadFile(path)
	if err != nil {
		return time.Time{} // zero time
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	if err != nil {
		return time.Time{}
	}
	return t
}

// UpdateLastUploadTime writes the current time to the last upload file.
func UpdateLastUploadTime(path string) {
	now := time.Now().Format(time.RFC3339)
	_ = os.WriteFile(path, []byte(now), 0644)
}
