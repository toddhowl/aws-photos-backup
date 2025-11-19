package photosbackup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRunBackup_Mock(t *testing.T) {
	dir := t.TempDir()

	// create a small fake photos library
	photosDir := filepath.Join(dir, "photos")
	if err := os.MkdirAll(photosDir, 0755); err != nil {
		t.Fatal(err)
	}
	// create two files with allowed extensions
	f1 := filepath.Join(photosDir, "img1.jpg")
	f2 := filepath.Join(photosDir, "img2.jpg")
	if err := os.WriteFile(f1, []byte("data1"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("data2"), 0644); err != nil {
		t.Fatal(err)
	}

	// write config pointing to this photos dir
	cfgPath := filepath.Join(dir, "config.yaml")
	cfgYAML := []byte("photos_library_path: " + photosDir + "\nallowed_extensions:\n  - .jpg\nlast_upload_file: last_upload_test.txt\ns3_bucket: test-bucket\nregion: us-east-1\n")
	if err := os.WriteFile(cfgPath, cfgYAML, 0644); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	mockClient, err := NewS3Client(true, nil)
	if err != nil {
		t.Fatalf("failed to create mock client: %v", err)
	}
	if err := RunBackup(ctx, cfgPath, mockClient); err != nil {
		t.Fatalf("RunBackup failed: %v", err)
	}

	// Expect photo_metadata.json to exist
	if _, err := os.Stat("photo_metadata.json"); err != nil {
		t.Fatalf("expected photo_metadata.json to be written: %v", err)
	}

	// Clean up generated metadata
	_ = os.Remove("photo_metadata.json")
}
