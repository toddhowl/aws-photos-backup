package photosbackup

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type FileState struct {
	Path       string    `json:"path"`
	Size       int64     `json:"size"`
	Completed  bool      `json:"completed"`
	StartTime  time.Time `json:"start_time,omitempty"`
	FinishTime time.Time `json:"finish_time,omitempty"`
}

type MonthState struct {
	ZipName        string               `json:"zip_name"`
	CompletedFiles map[string]FileState `json:"completed_files"`
	ZipProgress    int64                `json:"zip_progress"`
	UploadProgress int64                `json:"upload_progress"`
	StartTime      time.Time            `json:"start_time"`
	CompleteTime   time.Time            `json:"complete_time,omitempty"`
	UploadID       string               `json:"upload_id,omitempty"` // For multipart upload resume
}

type UploadState struct {
	CompletedMonths map[string]MonthState `json:"completed_months"` // map[year-month]MonthState
	LastSuccessful  time.Time             `json:"last_successful"`
	Version         int                   `json:"version"` // For future schema migrations
}

func LoadUploadState(path string) (*UploadState, error) {
	state := &UploadState{
		CompletedMonths: make(map[string]MonthState),
		Version:         1,
	}

	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return state, nil // no state file yet
		}
		return nil, fmt.Errorf("failed to open state file: %w", err)
	}
	defer f.Close()

	if err := json.NewDecoder(f).Decode(state); err != nil {
		return nil, fmt.Errorf("failed to decode state file: %w", err)
	}

	return state, nil
}

func SaveUploadState(path string, state *UploadState) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(state)
}
