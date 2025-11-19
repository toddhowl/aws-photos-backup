package photosbackup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

// S3API defines the minimal interface for S3 operations needed for mocking.
type S3API interface {
	PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	CreateMultipartUpload(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error)
	UploadPart(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.Options)) (*s3.UploadPartOutput, error)
	CompleteMultipartUpload(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error)
	AbortMultipartUpload(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error)
}

// MockS3Client implements S3API for testing (no real uploads)
type MockS3Client struct{}

func (m *MockS3Client) PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	fmt.Printf("[MOCK] PutObject called for bucket=%s, key=%s\n", *params.Bucket, *params.Key)
	return &s3.PutObjectOutput{}, nil
}

func (m *MockS3Client) GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	fmt.Printf("[MOCK] GetObject called for bucket=%s, key=%s\n", *params.Bucket, *params.Key)
	return &s3.GetObjectOutput{Body: io.NopCloser(strings.NewReader("mock data"))}, nil
}

func (m *MockS3Client) CreateMultipartUpload(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error) {
	fmt.Printf("[MOCK] CreateMultipartUpload called for bucket=%s, key=%s\n", *params.Bucket, *params.Key)
	return &s3.CreateMultipartUploadOutput{UploadId: aws.String("mock-upload-id")}, nil
}

func (m *MockS3Client) UploadPart(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.Options)) (*s3.UploadPartOutput, error) {
	partNum := int32(0)
	if params.PartNumber != nil {
		partNum = *params.PartNumber
	}
	fmt.Printf("[MOCK] UploadPart called for bucket=%s, key=%s, part=%d\n", *params.Bucket, *params.Key, partNum)
	return &s3.UploadPartOutput{ETag: aws.String(fmt.Sprintf("etag-%d", partNum))}, nil
}

func (m *MockS3Client) CompleteMultipartUpload(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error) {
	fmt.Printf("[MOCK] CompleteMultipartUpload called for bucket=%s, key=%s\n", *params.Bucket, *params.Key)
	return &s3.CompleteMultipartUploadOutput{Location: aws.String("/mock/location"), Bucket: params.Bucket, Key: params.Key}, nil
}

func (m *MockS3Client) AbortMultipartUpload(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error) {
	fmt.Printf("[MOCK] AbortMultipartUpload called for bucket=%s, key=%s, uploadId=%s\n", *params.Bucket, *params.Key, *params.UploadId)
	return &s3.AbortMultipartUploadOutput{}, nil
}

// UploadToS3 uploads the zip file to S3 using the provided context for cancellation.
func UploadToS3(ctx context.Context, s3Client S3API, bucket, key string, body io.Reader, storageClass string) error {
	// If the storage class is an archive type, skip attaching checksum (as verification there is impractical)
	sc := strings.ToUpper(storageClass)

	// If the body is a ReadSeeker (file) we can compute sizes and perform checksum-enabled uploads.
	if rs, ok := body.(io.ReadSeeker); ok {
		// determine size
		cur, err := rs.Seek(0, io.SeekEnd)
		if err != nil {
			return fmt.Errorf("failed to seek to end: %w", err)
		}
		size := cur
		if _, err := rs.Seek(0, io.SeekStart); err != nil {
			return fmt.Errorf("failed to reset seek: %w", err)
		}

		const partSize = 8 * 1024 * 1024 // 8MB per-part
		// If small enough, do a single PutObject with SHA256 checksum
		if sc == "GLACIER" || sc == "DEEP_ARCHIVE" || size <= int64(partSize) {
			// single PUT path (may include checksum if not archive)
			input := &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)}
			if storageClass != "" {
				input.StorageClass = types.StorageClass(storageClass)
			}
			if sc != "GLACIER" && sc != "DEEP_ARCHIVE" {
				// compute full SHA256
				h := sha256.New()
				if _, err := rs.Seek(0, io.SeekStart); err != nil {
					return fmt.Errorf("failed to seek for checksum: %w", err)
				}
				if _, err := io.Copy(h, rs); err != nil {
					return fmt.Errorf("failed to compute checksum: %w", err)
				}
				sum := fmt.Sprintf("%x", h.Sum(nil))
				if _, err := rs.Seek(0, io.SeekStart); err != nil {
					return fmt.Errorf("failed to reset after checksum: %w", err)
				}
				input.Body = rs
				algo := types.ChecksumAlgorithmSha256
				input.ChecksumAlgorithm = algo
				input.ChecksumSHA256 = aws.String(sum)
			} else {
				input.Body = rs
			}
			_, err := s3Client.PutObject(ctx, input)
			return err
		}

		// Multipart upload path (size > partSize)
		// Create multipart upload with checksum algorithm requested
		createIn := &s3.CreateMultipartUploadInput{Bucket: aws.String(bucket), Key: aws.String(key)}
		if storageClass != "" {
			createIn.StorageClass = types.StorageClass(storageClass)
		}
		// Request S3 to compute overall checksum if supported
		if sc != "GLACIER" && sc != "DEEP_ARCHIVE" {
			algo := types.ChecksumAlgorithmSha256
			createIn.ChecksumAlgorithm = algo
		}
		createOut, err := s3Client.CreateMultipartUpload(ctx, createIn)
		if err != nil {
			return fmt.Errorf("failed to create multipart upload: %w", err)
		}
		uploadID := createOut.UploadId

		completedParts := make([]types.CompletedPart, 0)
		partNum := int32(1)
		buf := make([]byte, partSize)
		for {
			n, err := io.ReadFull(rs, buf)
			if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
				// abort
				_, _ = s3Client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: aws.String(bucket), Key: aws.String(key), UploadId: uploadID})
				return fmt.Errorf("failed to read part: %w", err)
			}
			if n == 0 {
				break
			}
			partData := buf[:n]
			// compute SHA256 for the part
			ph := sha256.Sum256(partData)
			partSum := fmt.Sprintf("%x", ph[:])

			// upload part
			pr := bytes.NewReader(partData)
			upIn := &s3.UploadPartInput{
				Bucket:        aws.String(bucket),
				Key:           aws.String(key),
				PartNumber:    aws.Int32(partNum),
				UploadId:      uploadID,
				Body:          pr,
				ContentLength: aws.Int64(int64(n)),
			}
			if sc != "GLACIER" && sc != "DEEP_ARCHIVE" {
				algo := types.ChecksumAlgorithmSha256
				upIn.ChecksumAlgorithm = algo
				upIn.ChecksumSHA256 = aws.String(partSum)
			}

			upOut, err := s3Client.UploadPart(ctx, upIn)
			if err != nil {
				_, _ = s3Client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: aws.String(bucket), Key: aws.String(key), UploadId: uploadID})
				return fmt.Errorf("failed to upload part %d: %w", partNum, err)
			}

			completedParts = append(completedParts, types.CompletedPart{ETag: upOut.ETag, PartNumber: aws.Int32(partNum)})

			partNum++
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				break
			}
		}

		// Complete multipart upload
		cmpl := &types.CompletedMultipartUpload{Parts: completedParts}
		compIn := &s3.CompleteMultipartUploadInput{Bucket: aws.String(bucket), Key: aws.String(key), UploadId: uploadID, MultipartUpload: cmpl}
		_, err = s3Client.CompleteMultipartUpload(ctx, compIn)
		if err != nil {
			_, _ = s3Client.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{Bucket: aws.String(bucket), Key: aws.String(key), UploadId: uploadID})
			return fmt.Errorf("failed to complete multipart upload: %w", err)
		}
		return nil
	}

	// Non-seekable body: fall back to single PutObject without checksum
	input := &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String(key), Body: body}
	if storageClass != "" {
		input.StorageClass = types.StorageClass(storageClass)
	}
	_, err := s3Client.PutObject(ctx, input)
	return err
}

// S3Key returns the S3 key for a given year, zip name, and config.
func S3Key(cfg *Config, year, zipName string) string {
	format := cfg.S3KeyFormat
	if format == "" {
		format = "{year}/{zip}"
	}
	return strings.ReplaceAll(strings.ReplaceAll(format, "{year}", year), "{zip}", zipName)
}

// FileSHA256 computes the SHA256 checksum of a local file.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// S3SHA256 downloads the S3 object and computes its SHA256 checksum.
func S3SHA256(ctx context.Context, s3Client S3API, bucket, key string) (string, error) {
	out, err := s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return "", err
	}
	h := sha256.New()
	if out.Body != nil {
		defer out.Body.Close()
		io.Copy(h, out.Body)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// NewS3Client returns either a mock S3 client (if useMock is true) or a real S3 client.
// The real client is created using the provided awsCfg. If useMock is true, the function
// returns a *MockS3Client and nil error. If useMock is false, callers should construct
// an AWS SDK v2 client (e.g., s3.NewFromConfig) and pass it in via type assertion.
// This helper keeps tests able to obtain a mock client easily.
func NewS3Client(useMock bool, awsClient *s3.Client) (S3API, error) {
	if useMock {
		return &MockS3Client{}, nil
	}
	if awsClient == nil {
		return nil, fmt.Errorf("awsClient is nil")
	}
	return awsClient, nil
}
