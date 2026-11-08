package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestS3LiveReadWriteDelete(t *testing.T) {
	endpoint := os.Getenv("TEST_S3_ENDPOINT")
	bucket := os.Getenv("TEST_S3_BUCKET")
	accessKey := os.Getenv("TEST_S3_ACCESS_KEY")
	secretKey := os.Getenv("TEST_S3_SECRET_KEY")
	if endpoint == "" || bucket == "" {
		t.Skip("TEST_S3_ENDPOINT and TEST_S3_BUCKET are not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if os.Getenv("TEST_S3_CREATE_BUCKET") == "1" {
		if err := createLiveBucket(ctx, S3Config{
			Bucket: bucket, Region: os.Getenv("TEST_S3_REGION"),
			Endpoint: endpoint, AccessKey: accessKey, SecretKey: secretKey,
			ForcePathStyle: true,
		}); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewS3(ctx, S3Config{
		Bucket: bucket, Region: os.Getenv("TEST_S3_REGION"),
		Endpoint: endpoint, AccessKey: accessKey, SecretKey: secretKey,
		ForcePathStyle: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Health(ctx); err != nil {
		t.Fatal(err)
	}
	payload := []byte("hot potato s3 live acceptance " + time.Now().UTC().Format(time.RFC3339Nano))
	key, err := store.Save(ctx, "live-test", "probe", "acceptance.txt", payload)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := store.Open(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	if !bytes.Equal(raw, payload) || hex.EncodeToString(sum[:]) != sha256Hex(raw) {
		t.Fatal("s3 round trip content mismatch")
	}
	if err := store.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open(ctx, key); err == nil {
		t.Fatal("deleted object is still readable")
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func createLiveBucket(ctx context.Context, cfg S3Config) error {
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	loaded, err := awsconfig.LoadDefaultConfig(
		ctx, awsconfig.WithRegion(region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.AccessKey, cfg.SecretKey, "",
		)),
	)
	if err != nil {
		return err
	}
	client := awss3.NewFromConfig(loaded, func(options *awss3.Options) {
		options.UsePathStyle = true
		options.BaseEndpoint = aws.String(cfg.Endpoint)
	})
	_, err = client.CreateBucket(ctx, &awss3.CreateBucketInput{
		Bucket: aws.String(cfg.Bucket),
	})
	return err
}
