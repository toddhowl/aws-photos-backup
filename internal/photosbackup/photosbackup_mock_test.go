package photosbackup

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type mockS3Client struct {
	putObjectFunc         func(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	getObjectFunc         func(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	createMultipartFunc   func(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error)
	uploadPartFunc        func(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.Options)) (*s3.UploadPartOutput, error)
	completeMultipartFunc func(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error)
	abortMultipartFunc    func(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error)
}

func (m *mockS3Client) PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	return m.putObjectFunc(ctx, params, optFns...)
}

func (m *mockS3Client) GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	return m.getObjectFunc(ctx, params, optFns...)
}

func (m *mockS3Client) CreateMultipartUpload(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
	if m.createMultipartFunc != nil {
		return m.createMultipartFunc(ctx, params, optFns...)
	}
	return &s3.CreateMultipartUploadOutput{UploadId: aws.String("mock-upload-id")}, nil
}

func (m *mockS3Client) UploadPart(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.Options)) (*s3.UploadPartOutput, error) {
	if m.uploadPartFunc != nil {
		return m.uploadPartFunc(ctx, params, optFns...)
	}
	return &s3.UploadPartOutput{ETag: aws.String("mock-etag")}, nil
}

func (m *mockS3Client) CompleteMultipartUpload(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
	if m.completeMultipartFunc != nil {
		return m.completeMultipartFunc(ctx, params, optFns...)
	}
	return &s3.CompleteMultipartUploadOutput{Location: aws.String("/mock/location"), Bucket: params.Bucket, Key: params.Key}, nil
}

func (m *mockS3Client) AbortMultipartUpload(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
	if m.abortMultipartFunc != nil {
		return m.abortMultipartFunc(ctx, params, optFns...)
	}
	return &s3.AbortMultipartUploadOutput{}, nil
}

func TestUploadToS3_Mock(t *testing.T) {
	mock := &mockS3Client{
		putObjectFunc: func(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
			return &s3.PutObjectOutput{}, nil
		},
	}
	// Use an in-memory buffer for file data
	data := strings.NewReader("dummy zip data")
	err := UploadToS3(context.Background(), mock, "bucket", "key", data, "STANDARD")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestS3SHA256_Mock(t *testing.T) {
	expected := "hello world"
	mock := &mockS3Client{
		getObjectFunc: func(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
			return &s3.GetObjectOutput{
				Body: io.NopCloser(strings.NewReader(expected)),
			}, nil
		},
	}
	sum, err := S3SHA256(context.Background(), mock, "bucket", "key")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256([]byte(expected)))
	if sum != want {
		t.Errorf("expected %s, got %s", want, sum)
	}
}

// Test that multipart uploads include per-part checksum fields when uploading a seekable large file.
func TestUploadToS3_MultipartChecksums(t *testing.T) {
	// create temp file larger than multipart threshold (8MB)
	dir := t.TempDir()
	fname := dir + "/bigfile.bin"
	size := 9 * 1024 * 1024 // 9MB
	data := make([]byte, size)
	for i := range data {
		data[i] = byte(i % 256)
	}
	if err := os.WriteFile(fname, data, 0644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	var partCalls int
	mock := &mockS3Client{
		createMultipartFunc: func(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
			return &s3.CreateMultipartUploadOutput{UploadId: aws.String("mock-upload-id")}, nil
		},
		uploadPartFunc: func(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.Options)) (*s3.UploadPartOutput, error) {
			// verify checksum fields present for each part
			if params.ChecksumSHA256 == nil {
				t.Fatalf("expected ChecksumSHA256 to be set for part %v", params.PartNumber)
			}
			if params.ChecksumAlgorithm != s3types.ChecksumAlgorithmSha256 {
				t.Fatalf("expected ChecksumAlgorithm SHA256, got %v", params.ChecksumAlgorithm)
			}
			partCalls++
			return &s3.UploadPartOutput{ETag: aws.String("mock-etag")}, nil
		},
		completeMultipartFunc: func(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
			return &s3.CompleteMultipartUploadOutput{}, nil
		},
		abortMultipartFunc: func(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
			return &s3.AbortMultipartUploadOutput{}, nil
		},
	}

	f, err := os.Open(fname)
	if err != nil {
		t.Fatalf("open file: %v", err)
	}
	defer f.Close()

	if err := UploadToS3(context.Background(), mock, "bucket", "key", f, "STANDARD"); err != nil {
		t.Fatalf("UploadToS3 failed: %v", err)
	}

	if partCalls == 0 {
		t.Fatalf("expected multipart UploadPart to be called at least once")
	}
}
