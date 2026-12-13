// Package storage implementa el cliente de Backblaze B2 usando su API
// compatible con S3: subida multipart presignada, descarga firmada con TTL y
// gestión de objetos.
package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/fredyaranmx/musicapp/internal/config"
)

const maxPresignTTL = 7 * 24 * time.Hour

// Client envuelve el cliente S3 de B2/MinIO.
type Client struct {
	s3        *s3.Client
	presign   *s3.PresignClient
	bucket    string
	endpoint  string
	cdnBase   string
	pathStyle bool
}

// New construye el cliente con endpoint, credenciales y path-style de B2.
func New(ctx context.Context, cfg config.Config) (*Client, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.B2Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.B2KeyID, cfg.B2AppKey, "")),
	)
	if err != nil {
		return nil, fmt.Errorf("config aws: %w", err)
	}

	s3Client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.B2Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.B2Endpoint)
		}
		o.UsePathStyle = cfg.B2UsePathStyle
	})

	return &Client{
		s3:        s3Client,
		presign:   s3.NewPresignClient(s3Client),
		bucket:    cfg.B2Bucket,
		endpoint:  strings.TrimRight(cfg.B2Endpoint, "/"),
		cdnBase:   strings.TrimRight(cfg.CDNBaseURL, "/"),
		pathStyle: cfg.B2UsePathStyle,
	}, nil
}

// Ready comprueba que el bucket exista y sea accesible.
func (c *Client) Ready(ctx context.Context) error {
	_, err := c.s3.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(c.bucket)})
	return err
}

// Bucket devuelve el bucket configurado.
func (c *Client) Bucket() string { return c.bucket }

// PresignPut firma una subida simple.
func (c *Client) PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error) {
	req, err := c.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}, c.options(ttl))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

// PresignGet firma una descarga (o un Range sobre ella).
func (c *Client) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	req, err := c.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}, c.options(ttl))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

// CreateMultipart abre una subida multipart y devuelve su upload ID.
func (c *Client) CreateMultipart(ctx context.Context, key, contentType string) (string, error) {
	in := &s3.CreateMultipartUploadInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}
	if contentType != "" {
		in.ContentType = aws.String(contentType)
	}
	out, err := c.s3.CreateMultipartUpload(ctx, in)
	if err != nil {
		return "", err
	}
	if out.UploadId == nil {
		return "", errors.New("B2 no devolvió upload_id")
	}
	return *out.UploadId, nil
}

// PresignPart firma la subida de una parte.
func (c *Client) PresignPart(ctx context.Context, key, uploadID string, partNumber int32, ttl time.Duration) (string, error) {
	req, err := c.presign.PresignUploadPart(ctx, &s3.UploadPartInput{
		Bucket:     aws.String(c.bucket),
		Key:        aws.String(key),
		UploadId:   aws.String(uploadID),
		PartNumber: aws.Int32(partNumber),
	}, c.options(ttl))
	if err != nil {
		return "", err
	}
	return req.URL, nil
}

// CompletedPart es la parte ya subida, con el ETag que devolvió B2.
type CompletedPart struct {
	PartNumber int32  `json:"part_number"`
	ETag       string `json:"etag"`
}

// CompleteMultipart cierra la subida multipart.
func (c *Client) CompleteMultipart(ctx context.Context, key, uploadID string, parts []CompletedPart) error {
	if len(parts) == 0 {
		return errors.New("faltan partes para completar la subida")
	}
	completed := make([]s3types.CompletedPart, 0, len(parts))
	for _, p := range parts {
		if p.PartNumber <= 0 || p.ETag == "" {
			return fmt.Errorf("parte inválida: %d", p.PartNumber)
		}
		completed = append(completed, s3types.CompletedPart{
			ETag:       aws.String(strings.Trim(p.ETag, `"`)),
			PartNumber: aws.Int32(p.PartNumber),
		})
	}
	_, err := c.s3.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:          aws.String(c.bucket),
		Key:             aws.String(key),
		UploadId:        aws.String(uploadID),
		MultipartUpload: &s3types.CompletedMultipartUpload{Parts: completed},
	})
	return err
}

// AbortMultipart cancela una subida multipart.
func (c *Client) AbortMultipart(ctx context.Context, key, uploadID string) error {
	_, err := c.s3.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(c.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	})
	return err
}

// HeadObject comprueba que un objeto exista.
func (c *Client) HeadObject(ctx context.Context, key string) error {
	_, err := c.s3.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	return err
}

// DeleteObject borra un objeto. Se usa para limpiar pruebas y material
// descartado; el catálogo no borra audio de la biblioteca.
func (c *Client) DeleteObject(ctx context.Context, key string) error {
	_, err := c.s3.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	return err
}

// PublicURL devuelve la URL de arte pública. Si hay CDN configurado se usa;
// si no, se cae al endpoint S3 con path-style.
func (c *Client) PublicURL(key string) string {
	if c.cdnBase != "" {
		return c.cdnBase + "/" + strings.TrimLeft(key, "/")
	}
	if c.endpoint == "" {
		return ""
	}
	if c.pathStyle {
		return c.endpoint + "/" + c.bucket + "/" + strings.TrimLeft(key, "/")
	}
	return c.endpoint + "/" + strings.TrimLeft(key, "/")
}

func (c *Client) options(ttl time.Duration) func(*s3.PresignOptions) {
	if ttl <= 0 || ttl > maxPresignTTL {
		ttl = 15 * time.Minute
	}
	return func(o *s3.PresignOptions) { o.Expires = ttl }
}
