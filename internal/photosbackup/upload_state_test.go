package photosbackup

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestUploadState(t *testing.T) {
	tmpFile := "test_upload_state.json"
	defer os.Remove(tmpFile)

	// Create initial state
	state := &UploadState{
		CompletedMonths: make(map[string]MonthState),
		Version:         1,
		LastSuccessful:  time.Now(),
	}

	monthState := MonthState{
		ZipName: "2023-01_test.zip",
		CompletedFiles: map[string]FileState{
			"test.jpg": {
				Path:      "/test/test.jpg",
				Size:      1024,
				Completed: true,
				StartTime: time.Now().Add(-time.Hour),
			},
		},
		ZipProgress:    1024,
		UploadProgress: 512,
		StartTime:      time.Now().Add(-2 * time.Hour),
	}

	state.CompletedMonths["2023-01"] = monthState

	// Save state
	f, err := os.Create(tmpFile)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}
	err = json.NewEncoder(f).Encode(state)
	f.Close()
	if err != nil {
		t.Fatalf("Failed to encode state: %v", err)
	}

	// Load and verify
	loaded, err := LoadUploadState(tmpFile)
	if err != nil {
		t.Fatalf("Failed to load state: %v", err)
	}

	// Verify structure
	if loaded.Version != 1 {
		t.Errorf("Expected version 1, got %d", loaded.Version)
	}

	if len(loaded.CompletedMonths) != 1 {
		t.Fatalf("Expected 1 completed month, got %d", len(loaded.CompletedMonths))
	}

	ms, ok := loaded.CompletedMonths["2023-01"]
	if !ok {
		t.Fatal("Expected to find 2023-01 in completed months")
	}

	if ms.ZipName != "2023-01_test.zip" {
		t.Errorf("Expected zip name 2023-01_test.zip, got %s", ms.ZipName)
	}

	if ms.ZipProgress != 1024 {
		t.Errorf("Expected zip progress 1024, got %d", ms.ZipProgress)
	}

	if ms.UploadProgress != 512 {
		t.Errorf("Expected upload progress 512, got %d", ms.UploadProgress)
	}

	fs, ok := ms.CompletedFiles["test.jpg"]
	if !ok {
		t.Fatal("Expected to find test.jpg in completed files")
	}

	if fs.Size != 1024 {
		t.Errorf("Expected file size 1024, got %d", fs.Size)
	}

	if !fs.Completed {
		t.Error("Expected file to be marked as completed")
	}
}
