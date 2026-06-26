// Package objstore is a thin S3/MinIO client tuned for BioStream: streaming
// (multipart) uploads of large FASTQ files and ranged GETs so a worker fetches
// only its shard's byte range instead of the whole object.
package objstore

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/url"
	"time"

	"github.com/biostream/biostream/pkg/config"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Client wraps a MinIO client bound to a single bucket.
type Client struct {
	mc     *minio.Client
	bucket string
	region string
}

// New builds an object-store client.
func New(cfg config.S3) (*Client, error) {
	mc, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("minio client: %w", err)
	}
	return &Client{mc: mc, bucket: cfg.Bucket, region: cfg.Region}, nil
}

// EnsureBucket creates the bucket if it does not exist.
func (c *Client) EnsureBucket(ctx context.Context) error {
	ok, err := c.mc.BucketExists(ctx, c.bucket)
	if err != nil {
		return fmt.Errorf("bucket exists: %w", err)
	}
	if !ok {
		if err := c.mc.MakeBucket(ctx, c.bucket, minio.MakeBucketOptions{Region: c.region}); err != nil {
			return fmt.Errorf("make bucket: %w", err)
		}
	}
	return nil
}

// Ping checks connectivity for readiness probes.
func (c *Client) Ping(ctx context.Context) error {
	if _, err := c.mc.BucketExists(ctx, c.bucket); err != nil {
		return fmt.Errorf("object store unreachable: %w", err)
	}
	return nil
}

// PutStream uploads from r. Pass size = -1 for an unknown length: the client
// then performs a multipart upload with PartSize-sized parts, which is how
// large FASTQ files are stored without buffering them in memory.
func (c *Client) PutStream(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	_, err := c.mc.PutObject(ctx, c.bucket, key, r, size, minio.PutObjectOptions{
		ContentType: contentType,
		PartSize:    16 * 1024 * 1024, // 16 MiB parts
	})
	if err != nil {
		return fmt.Errorf("put object %s: %w", key, err)
	}
	return nil
}

// PutBytes uploads an in-memory payload (manifests, shard results).
func (c *Client) PutBytes(ctx context.Context, key string, data []byte, contentType string) error {
	return c.PutStream(ctx, key, bytes.NewReader(data), int64(len(data)), contentType)
}

// Get returns a reader over the full object.
func (c *Client) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	obj, err := c.mc.GetObject(ctx, c.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("get object %s: %w", key, err)
	}
	return obj, nil
}

// GetRange returns a reader over the byte range [start, end) of the object.
// This is the core of sharded reads: each worker fetches only its slice.
func (c *Client) GetRange(ctx context.Context, key string, start, end int64) (io.ReadCloser, error) {
	opts := minio.GetObjectOptions{}
	if err := opts.SetRange(start, end-1); err != nil { // SetRange is inclusive
		return nil, fmt.Errorf("set range: %w", err)
	}
	obj, err := c.mc.GetObject(ctx, c.bucket, key, opts)
	if err != nil {
		return nil, fmt.Errorf("get range %s [%d,%d): %w", key, start, end, err)
	}
	return obj, nil
}

// GetBytes reads a whole (small) object into memory.
func (c *Client) GetBytes(ctx context.Context, key string) ([]byte, error) {
	rc, err := c.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// PresignedGet returns a time-limited download URL for direct client access,
// so result files never stream through the services.
func (c *Client) PresignedGet(ctx context.Context, key string, expiry time.Duration) (string, error) {
	u, err := c.mc.PresignedGetObject(ctx, c.bucket, key, expiry, url.Values{})
	if err != nil {
		return "", fmt.Errorf("presign get %s: %w", key, err)
	}
	return u.String(), nil
}
