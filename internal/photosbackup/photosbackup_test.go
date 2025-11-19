package photosbackup

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGetLastUploadTimeAndUpdate(t *testing.T) {
	file := "test_last_upload.txt"
	defer os.Remove(file)
	UpdateLastUploadTime(file)
	t1 := GetLastUploadTime(file)
	if time.Since(t1) > time.Minute {
		t.Errorf("Last upload time not updated correctly: got %v", t1)
	}
}

func TestFindNewPhotosFiltersByExtension(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(dir+"/a.jpg", []byte("test"), 0644)
	os.WriteFile(dir+"/b.txt", []byte("test"), 0644)
	allowed := []string{".jpg"}
	files, excluded := FindNewPhotos(dir, time.Time{}, allowed)
	if len(files) != 1 || excluded[".txt"] != 1 {
		t.Errorf("Expected 1 jpg and 1 excluded txt, got files=%v, excluded=%v", files, excluded)
	}
}

func TestGroupPhotosByYearMonth(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/a.jpg"
	os.WriteFile(file, []byte("test"), 0644)
	old := time.Now().AddDate(-1, 0, 0)
	os.Chtimes(file, old, old)
	files := []string{file}
	groups := GroupPhotosByYearMonth(files)
	if len(groups) == 0 {
		t.Errorf("Expected at least one group, got %v", groups)
	}
}

func TestStreamingZipFiles(t *testing.T) {
	dir := t.TempDir()

	// Create test files
	testFiles := []string{
		dir + "/test1.jpg",
		dir + "/test2.jpg",
		dir + "/test3.jpg",
	}

	testData := []byte("test file content")
	testDataSize := int64(len(testData))
	for _, file := range testFiles {
		if err := os.WriteFile(file, testData, 0644); err != nil {
			t.Fatalf("Failed to create test file: %v", err)
		}
	}

	// Create zip file with progress tracking
	zipPath := filepath.Join(dir, "test.zip")
	progress := NewProgressTracker()
	cfg := &Config{ZipBufferSizeMB: 1} // 1MB buffer for testing
	err := ZipFilesWithConfig(zipPath, testFiles, cfg, progress)
	if err != nil {
		t.Fatalf("Failed to create zip: %v", err)
	}

	// Verify progress tracking
	percent, _ := progress.Progress() // Speed will vary based on system performance
	if percent < 99.9 {               // Allow for small rounding differences
		t.Errorf("Expected progress near 100%%, got %.1f%%", percent)
	}
	if progress.TotalBytes != testDataSize*int64(len(testFiles)) {
		t.Errorf("Expected total bytes %d, got %d", testDataSize*int64(len(testFiles)), progress.TotalBytes)
	}
	if progress.ProcessedBytes.Load() != progress.TotalBytes {
		t.Errorf("Processed bytes %d doesn't match total bytes %d", progress.ProcessedBytes.Load(), progress.TotalBytes)
	}

	// Verify zip contents
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("Failed to open zip: %v", err)
	}
	defer zr.Close()

	if len(zr.File) != len(testFiles) {
		t.Errorf("Expected %d files in zip, got %d", len(testFiles), len(zr.File))
	}

	// Check each file in the zip
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Errorf("Failed to open file in zip: %v", err)
			continue
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Errorf("Failed to read file content: %v", err)
			continue
		}
		if string(content) != string(testData) {
			t.Errorf("File content mismatch for %s", f.Name)
		}
	}
}
