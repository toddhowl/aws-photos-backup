package photosbackup

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Test ProcessAndUploadMetadata writes a metadata file and uploads it via the mock S3 client.
func TestProcessAndUploadMetadata(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()

	// create a couple of small dummy files to act as photos
	f1 := filepath.Join(tmpDir, "a.jpg")
	f2 := filepath.Join(tmpDir, "b.jpg")
	if err := os.WriteFile(f1, []byte("data1"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}
	if err := os.WriteFile(f2, []byte("data2"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	cfg := &Config{S3Bucket: "mock-bucket", StorageClass: "STANDARD"}
	metaPath := filepath.Join(tmpDir, "meta.json")
	metaKey := "meta/meta.json"

	// use the MockS3Client which should accept uploads
	mock := &MockS3Client{}

	if err := ProcessAndUploadMetadata(ctx, cfg, mock, []string{f1, f2}, metaPath, metaKey); err != nil {
		t.Fatalf("ProcessAndUploadMetadata returned error: %v", err)
	}

	// ensure metadata file exists and is valid JSON
	b, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("metadata file missing: %v", err)
	}
	var metas []PhotoMeta
	if err := json.Unmarshal(b, &metas); err != nil {
		t.Fatalf("metadata file not valid json: %v", err)
	}
	if len(metas) != 2 {
		t.Fatalf("expected 2 metadata entries, got %d", len(metas))
	}
}

// Test ProcessAndUploadPhotos creates grouped files, runs the process with a MockS3Client,
// and verifies that uploads completed and state was recorded.
func TestProcessAndUploadPhotos_Success(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	// work in tmpDir so zips and state land there
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	// Create files that will group into a single month based on mod time (use current time)
	f1 := filepath.Join(tmpDir, "p1.jpg")
	f2 := filepath.Join(tmpDir, "p2.jpg")
	if err := os.WriteFile(f1, []byte("one"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.WriteFile(f2, []byte("two"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	cfg := &Config{S3Bucket: "mock-bucket", StorageClass: "STANDARD", MaxConcurrentUploads: 2}
	mock := &MockS3Client{}
	statePath := filepath.Join(tmpDir, "upload_state_test.json")

	// run the process
	failedZips, failedUploads, err := ProcessAndUploadPhotos(ctx, cfg, mock, []string{f1, f2}, statePath, func(label string, percent float64, count, total int) {
		// progress callback - no-op
	})
	if err != nil {
		t.Fatalf("ProcessAndUploadPhotos error: %v", err)
	}
	if failedZips != 0 || failedUploads != 0 {
		t.Fatalf("expected no failures, got zips=%d uploads=%d", failedZips, failedUploads)
	}

	// verify state file exists and contains the completed month
	b, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("state file missing: %v", err)
	}
	var st UploadState
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatalf("failed to unmarshal state: %v", err)
	}
	if len(st.CompletedMonths) == 0 {
		t.Fatalf("expected at least one completed month in state")
	}
	// check that the CompleteTime is set for the month
	for _, ms := range st.CompletedMonths {
		if ms.CompleteTime.IsZero() {
			t.Fatalf("expected CompleteTime to be set for zip %s", ms.ZipName)
		}
	}
}
