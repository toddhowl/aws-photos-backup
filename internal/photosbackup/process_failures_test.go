package photosbackup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// failingMockS3 simulates transient failures for the first N calls, then succeeds.
type failingMockS3 struct {
	failCount int32
	failUntil int32
}

func (m *failingMockS3) PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	current := atomic.AddInt32(&m.failCount, 1)
	if current <= m.failUntil {
		return nil, errors.New("transient mock failure")
	}
	fmt.Printf("[MOCK] PutObject succeeded after %d failures for key=%s\n", current-1, *params.Key)
	return &s3.PutObjectOutput{}, nil
}

func (m *failingMockS3) GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	return &s3.GetObjectOutput{Body: io.NopCloser(strings.NewReader("mock"))}, nil
}

func (m *failingMockS3) CreateMultipartUpload(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
	return &s3.CreateMultipartUploadOutput{UploadId: aws.String("mock-upload-id")}, nil
}

func (m *failingMockS3) UploadPart(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.Options)) (*s3.UploadPartOutput, error) {
	return &s3.UploadPartOutput{ETag: aws.String("mock-etag")}, nil
}

func (m *failingMockS3) CompleteMultipartUpload(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
	return &s3.CompleteMultipartUploadOutput{Location: aws.String("/mock/location"), Bucket: params.Bucket, Key: params.Key}, nil
}

func (m *failingMockS3) AbortMultipartUpload(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
	return &s3.AbortMultipartUploadOutput{}, nil
}

// Test that transient failures are retried and eventually succeed when retries allow.
func TestProcessAndUploadPhotos_TransientFailures(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	f1 := filepath.Join(tmpDir, "t1.jpg")
	if err := os.WriteFile(f1, []byte("x"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	// failing mock that fails first 2 attempts; ProcessAndUploadPhotos uses 3 attempts, so it should succeed
	fm := &failingMockS3{failUntil: 2}
	cfg := &Config{S3Bucket: "mock-bucket", MaxConcurrentUploads: 1}
	statePath := filepath.Join(tmpDir, "state.json")

	fz, fu, err := ProcessAndUploadPhotos(ctx, cfg, fm, []string{f1}, statePath, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fz != 0 || fu != 0 {
		t.Fatalf("expected 0 failures, got zips=%d uploads=%d", fz, fu)
	}
	// failingMockS3 should have been called exactly 3 times (2 failures + 1 success)
	calls := atomic.LoadInt32(&fm.failCount)
	if calls != 3 {
		t.Fatalf("expected 3 PutObject attempts, got %d", calls)
	}
}

// Test that permanent failures are recorded as failed uploads after exhausting retries.
type alwaysFailS3 struct {
	callCount int32
}

func (a *alwaysFailS3) PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	atomic.AddInt32(&a.callCount, 1)
	return nil, errors.New("permanent mock failure")
}
func (a *alwaysFailS3) GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	return nil, errors.New("not implemented")
}

func (a *alwaysFailS3) CreateMultipartUpload(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
	return nil, errors.New("not implemented")
}

func (a *alwaysFailS3) UploadPart(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.Options)) (*s3.UploadPartOutput, error) {
	return nil, errors.New("not implemented")
}

func (a *alwaysFailS3) CompleteMultipartUpload(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
	return nil, errors.New("not implemented")
}

func (a *alwaysFailS3) AbortMultipartUpload(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
	return nil, errors.New("not implemented")
}

func TestProcessAndUploadPhotos_PermanentFailure(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("chdir: %v", err)
	}

	f1 := filepath.Join(tmpDir, "p1.jpg")
	if err := os.WriteFile(f1, []byte("x"), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}

	fm := &alwaysFailS3{}
	cfg := &Config{S3Bucket: "mock-bucket", MaxConcurrentUploads: 1}
	statePath := filepath.Join(tmpDir, "state.json")

	fz, fu, err := ProcessAndUploadPhotos(ctx, cfg, fm, []string{f1}, statePath, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fz != 0 {
		t.Fatalf("expected 0 zip failures, got %d", fz)
	}
	if fu == 0 {
		t.Fatalf("expected failed upload count > 0")
	}
	// PutObject should have been attempted 3 times (exhausted retries)
	calls := atomic.LoadInt32(&fm.callCount)
	if calls != 3 {
		t.Fatalf("expected 3 PutObject attempts for permanent failure, got %d", calls)
	}
}
