package photosbackup

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FindNewPhotos returns a list of new photo file paths since the given time, using EXIF date if available.
// It also returns a map of excluded file extension counts.
func FindNewPhotos(root string, since time.Time, allowedExts []string) ([]string, map[string]int) {
	var files []string
	seen := make(map[string]bool)
	excluded := make(map[string]int)
	allowed := make(map[string]bool)
	for _, ext := range allowedExts {
		allowed[strings.ToLower(ext)] = true
	}
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if !d.IsDir() && allowed[ext] {
			meta, err := getPhotoMeta(path)
			if err == nil && meta.Taken.After(since) {
				key := fmt.Sprintf("%s-%s", meta.Taken.Format("20060102T150405"), filepath.Base(path))
				if !seen[key] {
					files = append(files, path)
					seen[key] = true
				} else {
					log.Printf("[WARN] Duplicate photo skipped: %s", path)
				}
			}
		} else if !d.IsDir() {
			excluded[ext]++
		}
		return nil
	})
	return files, excluded
}

// GroupPhotosByYearMonth groups file paths by year and month using EXIF date if available.
func GroupPhotosByYearMonth(files []string) map[string][]string {
	result := make(map[string][]string)
	for _, file := range files {
		meta, err := getPhotoMeta(file)
		if err != nil {
			continue
		}
		key := fmt.Sprintf("%04d-%02d", meta.Taken.Year(), meta.Taken.Month())
		result[key] = append(result[key], file)
	}
	return result
}
