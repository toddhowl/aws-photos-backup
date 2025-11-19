package photosbackup

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
)

// RunBackup runs the backup flow using the provided context, config path and an S3 client.
// s3Client must be non-nil. This makes the function testable for both mock and real runs.
func RunBackup(ctx context.Context, cfgPath string, s3Client S3API) error {
	if s3Client == nil {
		return fmt.Errorf("s3Client cannot be nil")
	}

	cfg, err := LoadConfig(cfgPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	lastUpload := GetLastUploadTime(cfg.LastUploadFile)
	newPhotos, excluded := FindNewPhotos(cfg.PhotosLibrary, lastUpload, cfg.AllowedExtensions)

	if len(excluded) > 0 {
		log.Println("Excluded file summary:")
		for ext, count := range excluded {
			log.Printf("  %s: %d", ext, count)
		}
	}

	if len(newPhotos) == 0 {
		log.Println("No new photos to upload.")
		return nil
	}

	metaFilePath := "photo_metadata.json"
	metaKey := fmt.Sprintf("photo_metadata_%s.json", time.Now().Format("20060102"))
	if err := ProcessAndUploadMetadata(ctx, cfg, s3Client, newPhotos, metaFilePath, metaKey); err != nil {
		return fmt.Errorf("failed to process metadata: %w", err)
	}
	log.Println("[DONE] Uploaded photo_metadata.json to S3")

	barWidth := 40
	progressBar := func(label string, percent float64, count, total int) {
		filled := int(percent / 100 * float64(barWidth))
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		fmt.Printf("\r%s [%s] %3d%% (%d/%d)", label, bar, int(percent), count, total)
		if count == total {
			fmt.Println()
		}
	}

	_, _, err = ProcessAndUploadPhotos(ctx, cfg, s3Client, newPhotos, "upload_state.json", progressBar)
	if err != nil {
		return fmt.Errorf("failed to process photos: %w", err)
	}
	log.Println("Backup complete")
	return nil
}
