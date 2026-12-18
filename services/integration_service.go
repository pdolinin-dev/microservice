package services

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"highload-service/models"
)

type AuditArchive struct {
	client *minio.Client
	bucket string

	mu    sync.Mutex
	ready bool
}

func NewAuditArchive(endpoint, accessKey, secretKey, bucket string, secure bool) (*AuditArchive, error) {
	if accessKey == "" || secretKey == "" {
		return nil, fmt.Errorf("MINIO_ACCESS_KEY and MINIO_SECRET_KEY are required when MINIO_ENDPOINT is set")
	}
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: secure,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize MinIO client: %w", err)
	}
	return &AuditArchive{client: client, bucket: bucket}, nil
}

func (a *AuditArchive) Store(ctx context.Context, event models.UserEvent) error {
	if err := a.ensureBucket(ctx); err != nil {
		return err
	}

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode audit event: %w", err)
	}
	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return fmt.Errorf("generate audit object name: %w", err)
	}
	key := fmt.Sprintf("events/%s/%d-%x.json", event.OccurredAt.Format("2006/01/02"), event.UserID, suffix)
	_, err = a.client.PutObject(ctx, a.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType: "application/json",
	})
	if err != nil {
		return fmt.Errorf("store audit event in MinIO: %w", err)
	}
	return nil
}

func (a *AuditArchive) ensureBucket(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ready {
		return nil
	}
	exists, err := a.client.BucketExists(ctx, a.bucket)
	if err != nil {
		return fmt.Errorf("check audit bucket: %w", err)
	}
	if !exists {
		err = a.client.MakeBucket(ctx, a.bucket, minio.MakeBucketOptions{})
		if err != nil && minio.ToErrorResponse(err).Code != "BucketAlreadyOwnedByYou" {
			return fmt.Errorf("create audit bucket: %w", err)
		}
	}
	a.ready = true
	return nil
}
