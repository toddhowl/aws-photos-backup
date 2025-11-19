package photosbackup

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ProcessAndUploadMetadata collects EXIF metadata for the provided files, writes it to metaFilePath,
// and optionally uploads it to S3 using s3Client and metaKey. If s3Client is nil, it only writes the file locally.
func ProcessAndUploadMetadata(ctx context.Context, cfg *Config, s3Client S3API, files []string, metaFilePath, metaKey string) error {
	metas := make([]PhotoMeta, 0, len(files))
	for _, f := range files {
		m, _ := getPhotoMeta(f)
		metas = append(metas, m)
	}

	// Write metadata to local file
	b, err := json.MarshalIndent(metas, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}
	if err := os.WriteFile(metaFilePath, b, 0644); err != nil {
		return fmt.Errorf("failed to write metadata file: %w", err)
	}

	// Upload to S3 if client provided
	if s3Client != nil {
		f, err := os.Open(metaFilePath)
		if err != nil {
			return fmt.Errorf("failed to open metadata file for upload: %w", err)
		}
		defer f.Close()
		if err := UploadToS3(ctx, s3Client, cfg.S3Bucket, metaKey, f, cfg.StorageClass); err != nil {
			return fmt.Errorf("failed to upload metadata to s3: %w", err)
		}
	}

	return nil
}

// ProcessAndUploadPhotos groups files by year-month, zips each group, and optionally uploads zips to S3.
// It returns the number of failed zips and failed uploads.
func ProcessAndUploadPhotos(ctx context.Context, cfg *Config, s3Client S3API, files []string, statePath string, progress func(label string, percent float64, count, total int)) (int, int, error) {
	// Prepare state for resumable uploads
	state, err := LoadUploadState(statePath)
	if err != nil {
		log.Printf("[WARN] could not load upload state: %v", err)
		// continue with empty state
		state = &UploadState{CompletedMonths: make(map[string]MonthState), Version: 1}
	}

	groups := GroupPhotosByYearMonth(files)
	failedZips := 0
	failedUploads := 0

	// concurrency controls
	maxUploads := cfg.MaxConcurrentUploads
	if maxUploads <= 0 {
		// use number of CPUs as a reasonable default
		maxUploads = runtime.NumCPU()
		if maxUploads < 1 {
			maxUploads = 4
		}
	}

	type uploadJob struct {
		ym      string
		zipPath string
	}
	type uploadResult struct {
		ym  string
		ok  bool
		err error
	}

	jobs := make(chan uploadJob)
	results := make(chan uploadResult)

	var wg sync.WaitGroup

	// local random generator for jitter in backoff
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	// worker pool for uploads
	for i := 0; i < maxUploads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				// build S3 key
				year := strings.Split(job.ym, "-")[0]
				key := S3Key(cfg, year, filepath.Base(job.zipPath))

				// upload with retries
				err := func() error {
					attempts := 3
					var lastErr error
					for a := 0; a < attempts; a++ {
						select {
						case <-ctx.Done():
							return ctx.Err()
						default:
						}

						f, err := os.Open(job.zipPath)
						if err != nil {
							lastErr = err
							break
						}
						// ensure file closed
						func() {
							defer f.Close()
							lastErr = UploadToS3(ctx, s3Client, cfg.S3Bucket, key, f, cfg.StorageClass)
						}()

						if lastErr == nil {
							return nil
						}

						// backoff with jitter
						backoff := time.Duration(1<<a) * time.Second
						backoff += time.Duration(rng.Intn(500)) * time.Millisecond
						time.Sleep(backoff)
					}
					return lastErr
				}()

				if err != nil {
					results <- uploadResult{ym: job.ym, ok: false, err: err}
				} else {
					// remove local zip on success to save disk
					_ = os.Remove(job.zipPath)
					results <- uploadResult{ym: job.ym, ok: true, err: nil}
				}
			}
		}()
	}

	// dispatch zips (produce jobs), but skip already completed months from state
	totalToUpload := 0
	for ym, groupFiles := range groups {
		// skip if already completed in state
		if ms, ok := state.CompletedMonths[ym]; ok && !ms.CompleteTime.IsZero() {
			log.Printf("[INFO] skipping already completed month %s (zip=%s)", ym, ms.ZipName)
			continue
		}

		// create zip
		zipName := fmt.Sprintf("%s_%d.zip", ym, time.Now().Unix())
		if err := ZipFilesWithConfig(zipName, groupFiles, cfg, nil); err != nil {
			log.Printf("[ERROR] failed to create zip %s: %v", zipName, err)
			failedZips++
			// save partial state
			state.CompletedMonths[ym] = MonthState{ZipName: zipName, StartTime: time.Now()}
			_ = SaveUploadState(statePath, state)
			continue
		}

		// persist zip info to state before upload (allows resume)
		state.CompletedMonths[ym] = MonthState{ZipName: zipName, StartTime: time.Now()}
		_ = SaveUploadState(statePath, state)

		// enqueue upload job
		totalToUpload++
		jobs <- uploadJob{ym: ym, zipPath: zipName}
	}

	// close jobs channel then wait for workers to finish
	close(jobs)

	// collect results
	collected := 0
	for collected < totalToUpload {
		res := <-results
		collected++
		if res.ok {
			// mark complete
			ms := state.CompletedMonths[res.ym]
			ms.CompleteTime = time.Now()
			state.CompletedMonths[res.ym] = ms
			_ = SaveUploadState(statePath, state)
			if progress != nil {
				// compute a simple percent based on collected/totalToUpload
				percent := float64(collected) / float64(totalToUpload) * 100
				progress(res.ym, percent, collected, totalToUpload)
			}
		} else {
			log.Printf("[ERROR] upload failed for %s: %v", res.ym, res.err)
			failedUploads++
			// save state indicating failure (no complete time)
			ms := state.CompletedMonths[res.ym]
			ms.UploadProgress = 0
			state.CompletedMonths[res.ym] = ms
			_ = SaveUploadState(statePath, state)
			if progress != nil {
				percent := float64(collected) / float64(totalToUpload) * 100
				progress(res.ym, percent, collected, totalToUpload)
			}
		}
	}

	// wait for workers to finish
	wg.Wait()
	// drain results channel in case workers finished after our loop
	go func() {
		for range results {
		}
	}()

	return failedZips, failedUploads, nil
}
