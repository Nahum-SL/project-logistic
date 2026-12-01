package objectstore

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"project-logistic/backend/internal/platform/config"
)

const sampleChecksum = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func TestChecksumConversionRoundTrips(t *testing.T) {
	encoded, err := hexToBase64(sampleChecksum)
	if err != nil {
		t.Fatalf("hexToBase64: %v", err)
	}

	// Base64 of the SHA-256 of empty input, as S3 reports it.
	if encoded != "47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=" {
		t.Fatalf("encoded = %q", encoded)
	}

	decoded, err := base64ToHex(encoded)
	if err != nil || decoded != sampleChecksum {
		t.Fatalf("decoded = %q, %v", decoded, err)
	}
}

func TestHexToBase64RejectsInvalidChecksums(t *testing.T) {
	for _, value := range []string{"", "zz", sampleChecksum[:62], sampleChecksum + "00"} {
		if _, err := hexToBase64(value); err == nil {
			t.Errorf("hexToBase64(%q) should fail", value)
		}
	}
}

func TestClientHeadersDropsHostAndContentLength(t *testing.T) {
	signed := http.Header{}
	signed.Set("Host", "localhost:4566")
	signed.Set("Content-Length", "10")
	signed.Set("Content-Type", "application/pdf")
	signed.Set("X-Amz-Checksum-Sha256", "abc")

	headers := clientHeaders(signed)

	if len(headers) != 2 || headers["Content-Type"] != "application/pdf" || headers["X-Amz-Checksum-Sha256"] != "abc" {
		t.Fatalf("headers = %v", headers)
	}
}

func TestContentDispositionEscapesHostileNames(t *testing.T) {
	if got := contentDisposition("  "); got != "" {
		t.Errorf("blank name should give no header, got %q", got)
	}

	got := contentDisposition("invoice\r\nSet-Cookie: x=1.pdf")
	if strings.ContainsAny(got, "\r\n") {
		t.Fatalf("header contains a line break: %q", got)
	}

	if !strings.HasPrefix(contentDisposition("factura.pdf"), "attachment;") {
		t.Fatalf("unexpected disposition: %q", contentDisposition("factura.pdf"))
	}
}

// Presigning is computed locally, so this test needs neither network nor S3.
func newTestStore(t *testing.T) *Store {
	t.Helper()

	t.Setenv("AWS_ACCESS_KEY_ID", "test")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")

	store, err := New(context.Background(), config.Storage{
		Bucket:         "documents-local",
		Region:         "us-east-1",
		Endpoint:       "http://floci:4566",
		PublicEndpoint: "http://localhost:4566",
		UsePathStyle:   true,
		PresignTTL:     5 * time.Minute,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return store
}

func TestPresignUploadUsesPublicEndpointAndBindsTheUpload(t *testing.T) {
	store := newTestStore(t)
	fixed := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return fixed }

	request, err := store.PresignUpload(context.Background(), UploadParams{
		Key:               "documents/0b1c2d3e-0000-4000-8000-000000000000",
		ContentType:       "application/pdf",
		SizeBytes:         1234,
		ChecksumSHA256Hex: sampleChecksum,
	})
	if err != nil {
		t.Fatalf("PresignUpload: %v", err)
	}

	parsed, err := url.Parse(request.URL)
	if err != nil {
		t.Fatalf("invalid URL: %v", err)
	}

	if parsed.Host != "localhost:4566" {
		t.Errorf("URL host = %q, want the public endpoint", parsed.Host)
	}

	if !strings.HasPrefix(parsed.Path, "/documents-local/documents/") {
		t.Errorf("URL path = %q, want path-style bucket and key", parsed.Path)
	}

	if request.Method != http.MethodPut {
		t.Errorf("method = %q", request.Method)
	}

	if request.Headers["Content-Type"] != "application/pdf" {
		t.Errorf("headers = %v, want the signed Content-Type", request.Headers)
	}

	signedHeaders := strings.ToLower(parsed.Query().Get("X-Amz-SignedHeaders"))
	for _, name := range []string{"content-type", "x-amz-checksum-sha256"} {
		if !strings.Contains(signedHeaders, name) {
			t.Errorf("SignedHeaders = %q, missing %s", signedHeaders, name)
		}
	}

	if !request.ExpiresAt.Equal(fixed.Add(5 * time.Minute)) {
		t.Errorf("ExpiresAt = %v", request.ExpiresAt)
	}
}

func TestPresignUploadRejectsInvalidChecksum(t *testing.T) {
	store := newTestStore(t)

	_, err := store.PresignUpload(context.Background(), UploadParams{
		Key: "documents/x", ContentType: "application/pdf", SizeBytes: 1, ChecksumSHA256Hex: "nope",
	})
	if err == nil {
		t.Fatal("expected an error for an invalid checksum")
	}
}

func TestPresignDownloadSetsFilename(t *testing.T) {
	store := newTestStore(t)

	request, err := store.PresignDownload(context.Background(), "documents/x", "factura.pdf")
	if err != nil {
		t.Fatalf("PresignDownload: %v", err)
	}

	parsed, err := url.Parse(request.URL)
	if err != nil {
		t.Fatalf("invalid URL: %v", err)
	}

	if request.Method != http.MethodGet || parsed.Host != "localhost:4566" {
		t.Errorf("unexpected request: %+v", request)
	}

	if !strings.Contains(parsed.Query().Get("response-content-disposition"), "factura.pdf") {
		t.Errorf("query = %v, want a content disposition with the file name", parsed.Query())
	}
}
