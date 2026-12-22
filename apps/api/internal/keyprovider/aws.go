package keyprovider

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/arn"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/kms"

	"github.com/shravan-7/vaultly/internal/crypto"
)

// awsContextKey is the encryption context's name for the binding. CloudTrail
// logs it, and a key policy can require it.
const awsContextKey = "vaultly"

type awsKMS struct{ cfg aws.Config }

// newAWS signs in the way every AWS tool does: the environment, a shared
// profile, a web identity (EKS) or the machine's role. AWS_ACCESS_KEY_ID is
// also what S3-compatible export storage uses, which needn't be AWS's, so
// AWS_KMS_ACCESS_KEY_ID and AWS_KMS_SECRET_ACCESS_KEY come first.
func newAWS(ctx context.Context, getenv func(string) string) (*awsKMS, error) {
	var opts []func(*awsconfig.LoadOptions) error
	id, secret := getenv("AWS_KMS_ACCESS_KEY_ID"), getenv("AWS_KMS_SECRET_ACCESS_KEY")
	if (id == "") != (secret == "") {
		return nil, fmt.Errorf("%w: set AWS_KMS_ACCESS_KEY_ID and AWS_KMS_SECRET_ACCESS_KEY together", ErrProvider)
	}
	if id != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(id, secret, "")))
	}
	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("%w: AWS settings: %w", ErrProvider, err)
	}
	return &awsKMS{cfg: cfg}, nil
}

// client is one for the region the key is in, which its ARN says.
func (a *awsKMS) client(name string) (*kms.Client, error) {
	parsed, err := arn.Parse(name)
	if err != nil || parsed.Service != "kms" || parsed.Region == "" {
		return nil, fmt.Errorf("%w: the AWS key must be its full ARN (arn:aws:kms:REGION:ACCOUNT:key/ID)", ErrEntry)
	}
	return kms.NewFromConfig(a.cfg, func(o *kms.Options) { o.Region = parsed.Region }), nil
}

func (a *awsKMS) Seal(ctx context.Context, name string, dataKey []byte, id crypto.KeyID) (sealed []byte, canonical string, err error) {
	c, err := a.client(name)
	if err != nil {
		return nil, "", err
	}
	out, err := c.Encrypt(ctx, &kms.EncryptInput{
		KeyId: aws.String(name), Plaintext: dataKey, EncryptionContext: map[string]string{awsContextKey: binding(id)},
	})
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrProvider, err)
	}
	return out.CiphertextBlob, aws.ToString(out.KeyId), nil
}

func (a *awsKMS) Open(ctx context.Context, name string, sealed []byte, id crypto.KeyID) ([]byte, error) {
	c, err := a.client(name)
	if err != nil {
		return nil, err
	}
	// Naming the key stops a blob sealed with someone else's from opening.
	out, err := c.Decrypt(ctx, &kms.DecryptInput{
		KeyId: aws.String(name), CiphertextBlob: sealed, EncryptionContext: map[string]string{awsContextKey: binding(id)},
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrProvider, err)
	}
	return out.Plaintext, nil
}
