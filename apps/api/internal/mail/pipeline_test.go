package mail

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/shravan-7/vaultly/internal/crypto"
	"github.com/shravan-7/vaultly/internal/jobs"
	"github.com/shravan-7/vaultly/internal/service"
)

type queueStub struct{ tasks []*asynq.Task }

func (q *queueStub) EnqueueContext(_ context.Context, task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	q.tasks = append(q.tasks, task)
	return &asynq.TaskInfo{}, nil
}

type senderStub struct {
	sent []Message
	err  error
}

func (s *senderStub) Send(_ context.Context, msg *Message) error {
	s.sent = append(s.sent, *msg)
	return s.err
}

func testCipher(t *testing.T) *crypto.KeyRing {
	t.Helper()
	c, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{1: make([]byte, crypto.KeySize)}, 1)
	require.NoError(t, err)
	return c
}

const plainToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func queueVerification(t *testing.T, cipher *crypto.KeyRing) *asynq.Task {
	t.Helper()
	q := &queueStub{}
	outbox := NewOutbox(q, cipher, "https://app.vaultly.test/")
	require.NoError(t, outbox.SendAccountEmail(context.Background(), &service.AccountEmail{
		Kind: service.AccountEmailVerify, To: "ada@example.com",
		Token: plainToken, ExpiresAt: time.Now().Add(service.EmailVerificationTTL),
	}))
	require.Len(t, q.tasks, 1)
	return q.tasks[0]
}

// The API queues a sealed task (no token in Redis); the worker opens it and
// sends the rendered email with the link on the web app.
func TestOutboxToDispatcher_RoundTrip(t *testing.T) {
	cipher := testCipher(t)
	task := queueVerification(t, cipher)
	assert.Equal(t, jobs.TypeSendEmail, task.Type())
	assert.NotContains(t, string(task.Payload()), plainToken, "the queued payload must be sealed")
	assert.NotContains(t, string(task.Payload()), "ada@example.com", "the recipient is sealed too")

	core, logs := observer.New(zap.DebugLevel)
	sender := &senderStub{}
	require.NoError(t, NewDispatcher(sender, cipher, zap.New(core)).SendEmail(context.Background(), task.Payload()))

	require.Len(t, sender.sent, 1)
	msg := sender.sent[0]
	assert.Equal(t, "ada@example.com", msg.To)
	assert.Contains(t, msg.Text, "https://app.vaultly.test/verify-email#token="+plainToken)
	assert.Contains(t, msg.Text, "expires in 24 hours")
	assert.Contains(t, msg.HTML, plainToken)

	require.Equal(t, 1, logs.FilterMessage("email sent").Len())
	for _, e := range logs.All() {
		for k, v := range e.ContextMap() {
			s := fmt.Sprint(v)
			assert.NotContains(t, s, plainToken, "log field %s carries the token", k)
			assert.NotContains(t, s, "ada@example.com", "log field %s carries the full address", k)
		}
	}
}

func TestOutbox_PasswordResetLink(t *testing.T) {
	q := &queueStub{}
	cipher := testCipher(t)
	require.NoError(t, NewOutbox(q, cipher, "http://localhost:3000").SendAccountEmail(context.Background(), &service.AccountEmail{
		Kind: service.AccountEmailPasswordReset, To: "ada@example.com", Token: plainToken,
		ExpiresAt: time.Now().Add(service.PasswordResetTTL),
	}))
	env, err := openEnvelope(cipher, q.tasks[0].Payload())
	require.NoError(t, err)
	assert.Equal(t, TemplatePasswordReset, env.Template)
	assert.Equal(t, "http://localhost:3000/reset-password#token="+plainToken, env.Data.Link)
	assert.Equal(t, "1 hour", env.Data.ExpiresIn)
}

// Failures retrying can't fix are archived at once (SkipRetry); a provider
// hiccup is retried.
func TestDispatcher_FailureClasses(t *testing.T) {
	cipher := testCipher(t)
	payload := queueVerification(t, cipher).Payload()

	other, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{1: []byte(strings.Repeat("k", crypto.KeySize))}, 1)
	require.NoError(t, err)
	err = NewDispatcher(&senderStub{}, other, zap.NewNop()).SendEmail(context.Background(), payload)
	require.ErrorIs(t, err, asynq.SkipRetry, "an envelope sealed under another key never opens")

	// Sealed with a key this worker doesn't hold yet (mid-rotation): retried,
	// so a config fix delivers it, and never opened with another key.
	otherID, err := crypto.NewKeyRing(map[crypto.KeyID][]byte{2: []byte(strings.Repeat("k", crypto.KeySize))}, 2)
	require.NoError(t, err)
	err = NewDispatcher(&senderStub{}, otherID, zap.NewNop()).SendEmail(context.Background(), payload)
	require.ErrorIs(t, err, crypto.ErrUnknownKey)
	require.NotErrorIs(t, err, asynq.SkipRetry, "a missing key is retried")

	err = NewDispatcher(&senderStub{err: ErrPermanent}, cipher, zap.NewNop()).SendEmail(context.Background(), payload)
	require.ErrorIs(t, err, asynq.SkipRetry, "a rejected message isn't retried")

	err = NewDispatcher(&senderStub{err: errors.New("timeout")}, cipher, zap.NewNop()).SendEmail(context.Background(), payload)
	require.Error(t, err)
	assert.NotErrorIs(t, err, asynq.SkipRetry, "a transient failure is retried")
}

// A notice links to a page that acts on nothing, with no token and no expiry.
func TestOutbox_PasswordChangedNotice(t *testing.T) {
	q := &queueStub{}
	cipher := testCipher(t)
	require.NoError(t, NewOutbox(q, cipher, "https://app.vaultly.test").SendAccountEmail(context.Background(),
		&service.AccountEmail{Kind: service.AccountEmailPasswordChanged, To: "ada@example.com"}))
	env, err := openEnvelope(cipher, q.tasks[0].Payload())
	require.NoError(t, err)
	assert.Equal(t, TemplatePasswordChanged, env.Template)
	assert.Equal(t, "https://app.vaultly.test/forgot-password", env.Data.Link)
	assert.Empty(t, env.Data.ExpiresIn)
}

// A service account has no inbox (Slice 8.1): a grant to one expiring
// queues nothing, while the same email to a person is queued.
func TestOutbox_SkipsServiceAccounts(t *testing.T) {
	q := &queueStub{}
	outbox := NewOutbox(q, testCipher(t), "https://app.vaultly.test")
	email := func(to string) *service.VaultAccessEmail {
		return &service.VaultAccessEmail{
			Kind: service.VaultAccessEmailEnded, To: to, VaultID: uuid.New(), VaultName: "Staging", WorkspaceName: "Acme",
		}
	}
	require.NoError(t, outbox.SendVaultAccessEmail(context.Background(), email("4f1c@"+service.ServiceAccountEmailDomain)))
	require.NoError(t, outbox.SendVaultAccessEmail(context.Background(), email("CI@SERVICE-ACCOUNTS.VAULTLY.INVALID")))
	assert.Empty(t, q.tasks)
	require.NoError(t, outbox.SendVaultAccessEmail(context.Background(), email("ada@example.com")))
	assert.Len(t, q.tasks, 1)
}

func TestOutbox_UnknownKind(t *testing.T) {
	err := NewOutbox(&queueStub{}, testCipher(t), "https://x.test").SendAccountEmail(context.Background(),
		&service.AccountEmail{Kind: "nope"})
	assert.Error(t, err)
}

// An invitation links to /invite with the token in the fragment, and clips
// the user-written names it shows.
func TestOutbox_InviteEmail(t *testing.T) {
	q := &queueStub{}
	cipher := testCipher(t)
	long := strings.Repeat("x", 200)
	require.NoError(t, NewOutbox(q, cipher, "https://app.vaultly.test").SendInviteEmail(context.Background(), &service.InviteEmail{
		To: "ada@example.com", Token: plainToken, ExpiresAt: time.Now().Add(48 * time.Hour),
		InviterName: "Grace\nHopper", InviterEmail: "grace@example.com", WorkspaceName: long, Role: service.RoleViewer,
	}))
	env, err := openEnvelope(cipher, q.tasks[0].Payload())
	require.NoError(t, err)
	assert.Equal(t, TemplateWorkspaceInvite, env.Template)
	assert.Equal(t, "https://app.vaultly.test/invite#token="+plainToken, env.Data.Link)
	assert.Equal(t, "2 days", env.Data.ExpiresIn)
	assert.Equal(t, "Grace Hopper", env.Data.InviterName, "line breaks are flattened")
	assert.Len(t, []rune(env.Data.WorkspaceName), inviteTextMax, "long names are clipped")
	assert.Equal(t, "viewer", env.Data.Role)
}
