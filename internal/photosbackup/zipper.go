package photosbackup

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

// ProgressTracker tracks progress of zip and upload operations
type ProgressTracker struct {
	TotalBytes     int64
	ProcessedBytes atomic.Int64
	StartTime      time.Time
}

// NewProgressTracker creates a new progress tracker
func NewProgressTracker() *ProgressTracker {
	return &ProgressTracker{StartTime: time.Now()}
}

// Update updates the processed bytes count
func (p *ProgressTracker) Update(n int64) {
	p.ProcessedBytes.Add(n)
}

// Progress returns the current progress percentage and speed in MB/s
func (p *ProgressTracker) Progress() (float64, float64) {
	if p.TotalBytes == 0 {
		return 0, 0
	}
	processed := p.ProcessedBytes.Load()
	percent := float64(processed) / float64(p.TotalBytes) * 100
	elapsed := time.Since(p.StartTime).Seconds()
	speedMBps := float64(processed) / (1024 * 1024) / elapsed
	return percent, speedMBps
}

// ZipFiles zips the given files into a zip archive using streaming for memory efficiency.
func ZipFiles(zipName string, files []string) error {
	bufferSize := 4 * 1024 * 1024 // Default 4MB buffer
	return streamingZipFiles(zipName, files, bufferSize, nil)
}

// ZipFilesWithConfig zips files using configuration settings and progress tracking
func ZipFilesWithConfig(zipName string, files []string, cfg *Config, progress *ProgressTracker) error {
	bufferSize := 4 * 1024 * 1024 // Default 4MB buffer
	if cfg != nil && cfg.ZipBufferSizeMB > 0 {
		bufferSize = cfg.ZipBufferSizeMB * 1024 * 1024
	}
	return streamingZipFiles(zipName, files, bufferSize, progress)
}

// streamingZipFiles implements memory-efficient zip creation using a buffer.
func streamingZipFiles(zipName string, files []string, bufferSize int, progress *ProgressTracker) error {
	zipfile, err := os.Create(zipName)
	if err != nil {
		return fmt.Errorf("failed to create zip file: %v", err)
	}
	defer zipfile.Close()

	zw := zip.NewWriter(zipfile)
	defer zw.Close()

	// Calculate total size for progress tracking
	if progress != nil {
		var totalSize int64
		for _, file := range files {
			if info, err := os.Stat(file); err == nil {
				totalSize += info.Size()
			}
		}
		progress.TotalBytes = totalSize
	}

	buffer := make([]byte, bufferSize)
	for _, file := range files {
		if err := addFileToZipStreaming(zw, file, buffer, progress); err != nil {
			return fmt.Errorf("failed to add file %s to zip: %v", file, err)
		}
	}
	return nil
}

// addFileToZipStreaming adds a file to the zip archive using streaming.
func addFileToZipStreaming(zw *zip.Writer, filename string, buffer []byte, progress *ProgressTracker) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return err
	}

	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = filepath.Base(filename)
	header.Method = zip.Deflate

	w, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}

	if progress != nil {
		return copyBufferWithProgress(w, file, buffer, progress)
	}
	_, err = io.CopyBuffer(w, file, buffer)
	return err
}

// copyBufferWithProgress copies data using a buffer while updating progress
func copyBufferWithProgress(dst io.Writer, src io.Reader, buf []byte, progress *ProgressTracker) error {
	for {
		nr, err := src.Read(buf)
		if nr > 0 {
			nw, err := dst.Write(buf[0:nr])
			if err != nil {
				return err
			}
			if nw != nr {
				return fmt.Errorf("short write: wrote %d bytes out of %d", nw, nr)
			}
			progress.Update(int64(nw))
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}
