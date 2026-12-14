//go:build integration

package export

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// S3-compatible storage against a real S3 server (SeaweedFS; MinIO's images
// are no longer published): upload, a presigned URL that downloads the file
// under its name for an hour, and delete.
func TestS3Storage_Compatible(t *testing.T) {
	ctx := t.Context()
	const user, secret = "vaultly-test", "vaultly-test-secret"
	identities := `{"identities":[{"name":"vaultly","credentials":[{"accessKey":"` + user + `","secretKey":"` + secret +
		`"}],"actions":["Admin","Read","Write","List","Tagging"]}]}`
	container, err := testcontainers.Run(ctx, "chrislusf/seaweedfs:latest",
		testcontainers.WithExposedPorts("8333/tcp"),
		testcontainers.WithFiles(testcontainers.ContainerFile{
			Reader: strings.NewReader(identities), ContainerFilePath: "/etc/seaweedfs/s3.json", FileMode: 0o644,
		}),
		testcontainers.WithCmd("server", "-dir=/data", "-s3", "-s3.port=8333", "-s3.config=/etc/seaweedfs/s3.json"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("8333/tcp").WithStartupTimeout(90*time.Second)),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	endpoint, err := container.PortEndpoint(ctx, "8333/tcp", "http")
	require.NoError(t, err)

	storage := NewS3Storage(&S3Config{
		Bucket: "exports", Region: "us-east-1", Endpoint: endpoint,
		AccessKeyID: user, SecretKey: secret, UsePathStyle: true,
	})
	require.Eventually(t, func() bool {
		_, err = storage.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String("exports")})
		return err == nil
	}, 60*time.Second, time.Second, "create the bucket")

	key := Key("0b6f2c1e-3d8a-4f5b-9c7d-1e2f3a4b5c6d", "zip")
	require.NoError(t, storage.Put(ctx, key, []byte("encrypted zip bytes")))

	url, err := storage.PresignedURL(ctx, key, "vaultly-prod-2026-12-14.zip", time.Hour)
	require.NoError(t, err)
	assert.Contains(t, url, "X-Amz-Expires=3600")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
	assert.Equal(t, "encrypted zip bytes", string(body))
	assert.Contains(t, resp.Header.Get("Content-Disposition"), "vaultly-prod-2026-12-14.zip")
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))

	// An unsigned request is refused.
	plain, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/exports/"+key, http.NoBody)
	require.NoError(t, err)
	resp, err = http.DefaultClient.Do(plain)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	require.NoError(t, storage.Delete(ctx, key))
	_, err = storage.Read(ctx, key)
	require.Error(t, err, "deleted")
	require.ErrorIs(t, storage.Put(ctx, "../escape", nil), ErrBadKey)
}
