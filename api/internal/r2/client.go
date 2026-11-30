// SPDX-FileCopyrightText: 2026 Juan Medina
// SPDX-License-Identifier: MIT
package r2

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

const avatarPrefix = "avatars/"

// AllowedContentTypes lists the MIME types accepted for avatar uploads.
var AllowedContentTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

// MaxAvatarBytes is the maximum accepted avatar file size.
const MaxAvatarBytes = 2 * 1024 * 1024 // 2 MB

// Client wraps an R2 bucket for direct object uploads.
type Client struct {
	s3        *s3.Client
	bucket    string
	publicURL string // e.g. https://assets.yurnik.social
}

// Config holds the R2 credentials and bucket info read from env vars.
type Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	PublicURL       string
}

// NewClient creates an R2 client from the given config.
func NewClient(cfg Config) *Client {
	endpoint := fmt.Sprintf("https://%s.r2.cloudflarestorage.com", cfg.AccountID)

	s3Client := s3.New(s3.Options{
		BaseEndpoint: aws.String(endpoint),
		Region:       "auto",
		Credentials:  credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
	})

	return &Client{
		s3:        s3Client,
		bucket:    cfg.Bucket,
		publicURL: cfg.PublicURL,
	}
}

// UploadAvatar writes the avatar body directly to R2 and returns the public URL.
// The key is deterministic (avatars/<userID>) so each upload overwrites the previous.
// contentType must be one of AllowedContentTypes — callers must validate before calling.
func (c *Client) UploadAvatar(ctx context.Context, userID, contentType string, body io.Reader, size int64) (string, error) {
	key := avatarPrefix + userID

	_, err := c.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
		Body:          body,
	})
	if err != nil {
		return "", fmt.Errorf("upload avatar: %w", err)
	}

	// Append a timestamp so the stored URL is unique per upload. The browser
	// and CDN treat ?v=<ts> as a distinct URL, busting any cached copy of the
	// previous avatar without any client-side state.
	return fmt.Sprintf("%s/%s?v=%d", c.publicURL, key, time.Now().Unix()), nil
}

// PublicURL returns the configured public base URL for the R2 bucket.
func (c *Client) PublicURL() string {
	return c.publicURL
}

// PutBytes uploads raw bytes to R2 under key with the given content type.
func (c *Client) PutBytes(ctx context.Context, key, contentType string, data []byte) error {
	_, err := c.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(int64(len(data))),
		Body:          bytes.NewReader(data),
	})
	if err != nil {
		return fmt.Errorf("put bytes %s: %w", key, err)
	}
	return nil
}

// GetBytes downloads an object from R2. If the key does not exist, it returns
// (nil, false, nil).
func (c *Client) GetBytes(ctx context.Context, key string) ([]byte, bool, error) {
	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		var noKey *types.NoSuchKey
		var respErr *awshttp.ResponseError
		if errors.As(err, &noKey) || (errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("get bytes %s: %w", key, err)
	}
	defer out.Body.Close()

	data, err := io.ReadAll(out.Body)
	if err != nil {
		return nil, false, fmt.Errorf("read bytes %s: %w", key, err)
	}
	return data, true, nil
}
