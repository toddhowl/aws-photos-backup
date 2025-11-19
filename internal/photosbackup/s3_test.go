package photosbackup

import (
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestNewS3Client_Mock(t *testing.T) {
	c, err := NewS3Client(true, nil)
	if err != nil {
		t.Fatalf("expected no error for mock client, got %v", err)
	}
	if _, ok := c.(*MockS3Client); !ok {
		t.Fatalf("expected *MockS3Client, got %T", c)
	}
}

func TestNewS3Client_RealRequiresClient(t *testing.T) {
	c, err := NewS3Client(false, nil)
	if err == nil {
		t.Fatalf("expected error when awsClient is nil, got client %v", c)
	}
}

func TestNewS3Client_RealWithClient(t *testing.T) {
	// Ensure that passing a non-nil s3.Client returns an S3API without error.
	// We don't need a live AWS client here; just create a zero-value s3.Client and pass its pointer.
	var awsClient s3.Client
	c, err := NewS3Client(false, &awsClient)
	if err != nil {
		t.Fatalf("expected no error when awsClient provided, got %v", err)
	}
	if c == nil {
		t.Fatalf("expected non-nil client when awsClient provided")
	}
}
