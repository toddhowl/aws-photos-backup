package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"

	"aws-photos-backup/internal/photosbackup"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func main() {
	useMock := flag.Bool("mock-s3", false, "Use mock S3 client (no real uploads)")
	flag.Parse()

	cfg, err := photosbackup.LoadConfig("config.yaml")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	var s3Client photosbackup.S3API
	if *useMock {
		var err error
		s3Client, err = photosbackup.NewS3Client(true, nil)
		if err != nil {
			log.Fatalf("failed to create mock s3 client: %v", err)
		}
		fmt.Println("[INFO] Using mock S3 client. No real uploads will occur.")
	} else {
		awsCfg, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(cfg.Region))
		if err != nil {
			log.Fatalf("failed to load AWS config: %v", err)
		}
		awsClient := s3.NewFromConfig(awsCfg)
		s3Client, err = photosbackup.NewS3Client(false, awsClient)
		if err != nil {
			log.Fatalf("failed to create s3 client: %v", err)
		}
	}

	ctx := context.Background()
	lastUpload := photosbackup.GetLastUploadTime(cfg.LastUploadFile)
	newPhotos, excluded := photosbackup.FindNewPhotos(cfg.PhotosLibrary, lastUpload, cfg.AllowedExtensions)

	if len(excluded) > 0 {
		fmt.Println("Excluded file summary:")
		for ext, count := range excluded {
			fmt.Printf("  %s: %d\n", ext, count)
		}
	}

	if len(newPhotos) == 0 {
		fmt.Println("No new photos to upload.")
		return
	}

	// Apply test mode limit
	if cfg.TestModeLimit > 0 && len(newPhotos) > cfg.TestModeLimit {
		newPhotos = newPhotos[:cfg.TestModeLimit]
		fmt.Printf("Test mode: Limited to %d files\n", cfg.TestModeLimit)
	}

	metaFilePath := "photo_metadata.json"
	metaKey := "test/photo_metadata.json"
	err = photosbackup.ProcessAndUploadMetadata(ctx, cfg, s3Client, newPhotos, metaFilePath, metaKey)
	if err != nil {
		log.Fatalf("Failed to process metadata: %v", err)
	}
	fmt.Println("[DONE] Uploaded photo_metadata.json to S3")

	barWidth := 40
	progressBar := func(label string, percent float64, count, total int) {
		filled := int(percent / 100 * float64(barWidth))
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		fmt.Printf("\r%s [%s] %3d%% (%d/%d)", label, bar, int(percent), count, total)
		if count == total {
			fmt.Println()
		}
	}

	failedZips, failedUploads, err := photosbackup.ProcessAndUploadPhotos(ctx, cfg, s3Client, newPhotos, "upload_state_test.json", progressBar)
	if err != nil {
		log.Fatalf("Failed to process photos: %v", err)
	}
	fmt.Printf("\nTest upload complete. Failed zips: %d, failed uploads: %d\n", failedZips, failedUploads)
}
