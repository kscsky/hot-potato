package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type options struct {
	source string
	prefix string
	dryRun bool
	verify bool
}

func main() {
	var opts options
	flag.StringVar(&opts.source, "source", envOr("HP_STORAGE_DIR", "data/storage"), "本地存储目录")
	flag.StringVar(&opts.prefix, "prefix", "", "对象键前缀，例如 workspace/")
	flag.BoolVar(&opts.dryRun, "dry-run", false, "只列出将要上传的对象")
	flag.BoolVar(&opts.verify, "verify", true, "上传后下载并校验 SHA-256")
	flag.Parse()

	if err := run(context.Background(), opts); err != nil {
		fmt.Fprintln(os.Stderr, "migration failed:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, opts options) error {
	root, err := filepath.Abs(opts.source)
	if err != nil {
		return err
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return fmt.Errorf("source %s is not a directory", root)
	}
	files := []string{}
	if err := filepath.WalkDir(root, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink not supported: %s", current)
		}
		files = append(files, current)
		return nil
	}); err != nil {
		return err
	}
	if opts.dryRun {
		for _, file := range files {
			rel, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			fmt.Println("would upload", path.Join(strings.TrimPrefix(opts.prefix, "/"), filepath.ToSlash(rel)))
		}
		return nil
	}

	bucket := strings.TrimSpace(os.Getenv("HP_S3_BUCKET"))
	if bucket == "" {
		return fmt.Errorf("HP_S3_BUCKET is required")
	}
	region := envOr("HP_S3_REGION", "us-east-1")
	options := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(region)}
	accessKey := strings.TrimSpace(os.Getenv("HP_S3_ACCESS_KEY"))
	secretKey := os.Getenv("HP_S3_SECRET_KEY")
	if accessKey != "" || secretKey != "" {
		options = append(options, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(accessKey, secretKey, ""),
		))
	}
	loaded, err := awsconfig.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return err
	}
	client := s3.NewFromConfig(loaded, func(options *s3.Options) {
		options.UsePathStyle = envBool("HP_S3_FORCE_PATH_STYLE")
		if endpoint := strings.TrimSpace(os.Getenv("HP_S3_ENDPOINT")); endpoint != "" {
			options.BaseEndpoint = aws.String(endpoint)
		}
	})
	if _, err := client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(bucket)}); err != nil {
		return fmt.Errorf("bucket %s unavailable: %w", bucket, err)
	}

	prefix := strings.Trim(opts.prefix, "/")
	if prefix != "" {
		prefix += "/"
	}
	uploaded, verified := 0, 0
	for _, file := range files {
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		key := prefix + filepath.ToSlash(rel)
		payload, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}
		expected := sha256.Sum256(payload)
		if _, err := client.PutObject(ctx, &s3.PutObjectInput{
			Bucket: aws.String(bucket), Key: aws.String(key),
			Body: bytes.NewReader(payload),
		}); err != nil {
			return fmt.Errorf("upload %s: %w", key, err)
		}
		uploaded++
		if opts.verify {
			out, err := client.GetObject(ctx, &s3.GetObjectInput{
				Bucket: aws.String(bucket), Key: aws.String(key),
			})
			if err != nil {
				return fmt.Errorf("verify download %s: %w", key, err)
			}
			raw, readErr := io.ReadAll(out.Body)
			_ = out.Body.Close()
			if readErr != nil {
				return fmt.Errorf("verify read %s: %w", key, readErr)
			}
			actual := sha256.Sum256(raw)
			if actual != expected {
				return fmt.Errorf("checksum mismatch for %s", key)
			}
			verified++
		}
	}
	fmt.Printf("migrated %d objects to s3://%s (verified=%d)\n", uploaded, bucket, verified)
	return nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
