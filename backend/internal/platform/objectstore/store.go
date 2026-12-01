// Package objectstore wraps the S3 operations the API needs: presigning
// uploads and downloads, and inspecting an uploaded object.
//
// The API talks to S3 through one endpoint (Endpoint) but signs URLs for
// another (PublicEndpoint), because the client that receives a presigned URL
// may not be able to reach the address the API uses. Against AWS both are the
// default endpoint and the distinction disappears.
package objectstore

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"project-logistic/backend/internal/platform/config"
)

// ErrNotFound is returned by Stat when the object does not exist.
var ErrNotFound = errors.New("object not found")

// PresignedRequest is everything a client needs to perform a signed request.
type PresignedRequest struct {
	URL       string
	Method    string
	Headers   map[string]string
	ExpiresAt time.Time
}

// UploadParams describes the object a client is allowed to upload. S3 rejects
// an upload whose content type, length or SHA-256 differs from these values.
type UploadParams struct {
	Key               string
	ContentType       string
	SizeBytes         int64
	ChecksumSHA256Hex string
}

// ObjectInfo is what Stat reports about a stored object.
type ObjectInfo struct {
	SizeBytes int64
	// ContentType is the media type stored with the object; empty when unknown.
	ContentType string
	// ChecksumSHA256Hex is empty when S3 holds no SHA-256 for the object.
	ChecksumSHA256Hex string
}

type Store struct {
	bucket    string
	ttl       time.Duration
	client    *s3.Client
	presigner *s3.PresignClient
	now       func() time.Time
}

// New builds a Store. Credentials come from the AWS SDK default chain.
func New(ctx context.Context, cfg config.Storage) (*Store, error) {
	if !cfg.Enabled() {
		return nil, errors.New("object storage is not configured")
	}

	awsConfig, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(cfg.Region))
	if err != nil {
		return nil, fmt.Errorf("load AWS configuration: %w", err)
	}

	publicEndpoint := cfg.PublicEndpoint
	if publicEndpoint == "" {
		publicEndpoint = cfg.Endpoint
	}

	internal := s3.NewFromConfig(awsConfig, clientOptions(cfg.Endpoint, cfg.UsePathStyle))
	public := s3.NewFromConfig(awsConfig, clientOptions(publicEndpoint, cfg.UsePathStyle))

	return &Store{
		bucket:    cfg.Bucket,
		ttl:       cfg.PresignTTL,
		client:    internal,
		presigner: s3.NewPresignClient(public),
		now:       time.Now,
	}, nil
}

func clientOptions(endpoint string, usePathStyle bool) func(*s3.Options) {
	return func(options *s3.Options) {
		if endpoint != "" {
			options.BaseEndpoint = aws.String(endpoint)
		}

		options.UsePathStyle = usePathStyle
	}
}

// PresignUpload returns a PUT request the client can send directly to S3.
// The returned headers must be sent exactly as given.
func (s *Store) PresignUpload(ctx context.Context, params UploadParams) (PresignedRequest, error) {
	checksum, err := hexToBase64(params.ChecksumSHA256Hex)
	if err != nil {
		return PresignedRequest{}, fmt.Errorf("checksum: %w", err)
	}

	request, err := s.presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:         aws.String(s.bucket),
		Key:            aws.String(params.Key),
		ContentType:    aws.String(params.ContentType),
		ContentLength:  aws.Int64(params.SizeBytes),
		ChecksumSHA256: aws.String(checksum),
	}, s3.WithPresignExpires(s.ttl))
	if err != nil {
		return PresignedRequest{}, fmt.Errorf("presign upload: %w", err)
	}

	return s.toPresigned(request.URL, request.Method, request.SignedHeader), nil
}

// PresignDownload returns a GET request for the object. When filename is set,
// the response asks the browser to save the file under that name.
func (s *Store) PresignDownload(ctx context.Context, key, filename string) (PresignedRequest, error) {
	input := &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	}

	if disposition := contentDisposition(filename); disposition != "" {
		input.ResponseContentDisposition = aws.String(disposition)
	}

	request, err := s.presigner.PresignGetObject(ctx, input, s3.WithPresignExpires(s.ttl))
	if err != nil {
		return PresignedRequest{}, fmt.Errorf("presign download: %w", err)
	}

	return s.toPresigned(request.URL, request.Method, request.SignedHeader), nil
}

// Stat returns the size and SHA-256 of a stored object, or ErrNotFound.
func (s *Store) Stat(ctx context.Context, key string) (ObjectInfo, error) {
	output, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket:       aws.String(s.bucket),
		Key:          aws.String(key),
		ChecksumMode: types.ChecksumModeEnabled,
	})
	if err != nil {
		if isNotFound(err) {
			return ObjectInfo{}, ErrNotFound
		}

		return ObjectInfo{}, fmt.Errorf("head object: %w", err)
	}

	info := ObjectInfo{
		SizeBytes:   aws.ToInt64(output.ContentLength),
		ContentType: aws.ToString(output.ContentType),
	}

	if output.ChecksumSHA256 != nil {
		checksum, err := base64ToHex(*output.ChecksumSHA256)
		if err != nil {
			return ObjectInfo{}, fmt.Errorf("decode object checksum: %w", err)
		}

		info.ChecksumSHA256Hex = checksum
	}

	return info, nil
}

func (s *Store) toPresigned(rawURL, method string, signed http.Header) PresignedRequest {
	return PresignedRequest{
		URL:       rawURL,
		Method:    method,
		Headers:   clientHeaders(signed),
		ExpiresAt: s.now().Add(s.ttl).UTC(),
	}
}

// clientHeaders keeps the signed headers a client must send itself. Host and
// Content-Length are set by every HTTP client, and browsers forbid setting them.
func clientHeaders(signed http.Header) map[string]string {
	headers := make(map[string]string, len(signed))

	for name, values := range signed {
		if len(values) == 0 {
			continue
		}

		switch strings.ToLower(name) {
		case "host", "content-length":
			continue
		}

		headers[name] = values[0]
	}

	return headers
}

func isNotFound(err error) bool {
	var notFound *types.NotFound
	if errors.As(err, &notFound) {
		return true
	}

	var apiError smithy.APIError
	if errors.As(err, &apiError) {
		switch apiError.ErrorCode() {
		case "NotFound", "NoSuchKey":
			return true
		}
	}

	return false
}

// contentDisposition builds an attachment header. mime.FormatMediaType quotes
// the name and encodes non-ASCII characters, which prevents header injection
// through a hostile file name.
func contentDisposition(filename string) string {
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return ""
	}

	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": filename})
	if disposition == "" {
		return "attachment"
	}

	return disposition
}

func hexToBase64(value string) (string, error) {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		return "", errors.New("must be a 64-character hexadecimal SHA-256")
	}

	return base64.StdEncoding.EncodeToString(raw), nil
}

func base64ToHex(value string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return "", err
	}

	return hex.EncodeToString(raw), nil
}
