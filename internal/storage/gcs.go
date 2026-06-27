package storage

import (
	"context"
	"fmt"
	"io"
	"path"
	"time"

	"cloud.google.com/go/storage"
	"github.com/google/uuid"
	"google.golang.org/api/option"

	"chatapp/internal/config"
)

// GCS uploads image bytes to a Google Cloud Storage bucket and returns the
// object's public URL. Only the URL is persisted in Postgres.
type GCS struct {
	client     *storage.Client
	bucket     string
	publicBase string
}

// NewGCS builds a GCS uploader from config. It honors STORAGE_EMULATOR_HOST
// (set by config) so fake-gcs-server can be used for local development.
func NewGCS(ctx context.Context, cfg *config.Config) (*GCS, error) {
	var opts []option.ClientOption
	if cfg.GCSCredentialsFile != "" {
		opts = append(opts, option.WithCredentialsFile(cfg.GCSCredentialsFile))
	}
	if cfg.GCSEmulatorHost != "" {
		// fake-gcs-server: no auth, custom endpoint.
		opts = append(opts, option.WithEndpoint(cfg.GCSEmulatorHost+"/storage/v1/"), option.WithoutAuthentication())
	}

	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("gcs client: %w", err)
	}

	publicBase := cfg.GCSPublicBaseURL
	if publicBase == "" {
		publicBase = fmt.Sprintf("https://storage.googleapis.com/%s", cfg.GCSBucket)
	}

	return &GCS{client: client, bucket: cfg.GCSBucket, publicBase: publicBase}, nil
}

// Upload streams data to a uniquely-named object under "images/" and returns
// its URL. contentType should be the image MIME type.
func (g *GCS) Upload(ctx context.Context, filename, contentType string, data io.Reader) (string, error) {
	objectName := fmt.Sprintf("images/%d-%s%s", time.Now().Unix(), uuid.NewString(), path.Ext(filename))

	w := g.client.Bucket(g.bucket).Object(objectName).NewWriter(ctx)
	w.ContentType = contentType
	if _, err := io.Copy(w, data); err != nil {
		_ = w.Close()
		return "", fmt.Errorf("upload object: %w", err)
	}
	if err := w.Close(); err != nil {
		return "", fmt.Errorf("finalize object: %w", err)
	}

	return fmt.Sprintf("%s/%s", g.publicBase, objectName), nil
}

// Close releases the underlying client.
func (g *GCS) Close() error {
	return g.client.Close()
}
