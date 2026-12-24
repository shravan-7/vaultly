package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

const (
	// FavoriteLimit is how many favorites someone can have in a workspace.
	FavoriteLimit = 50
	// recentSecrets is how many of the secrets opened last are listed.
	recentSecrets = 8
)

// ErrFavoriteLimit: FavoriteLimit favorites per person per workspace.
var ErrFavoriteLimit = errors.New("favorite limit reached")

// SecretAtHand is a secret as a shortcut names it.
type SecretAtHand struct {
	ID        uuid.UUID
	VaultID   uuid.UUID
	VaultName string
	Type      SecretType
	Label     string
}

// SecretsAtHand are someone's shortcuts.
type SecretsAtHand struct {
	Favorites []SecretAtHand // by name
	Recent    []SecretAtHand // the latest opened first
}

// FavoriteStore is the persistence port for favorites. It lists only secrets
// in vaults the person can open now.
type FavoriteStore interface {
	// Add keeps a secret, or ErrSecretNotFound or ErrFavoriteLimit.
	Add(ctx context.Context, workspaceID, userID, secretID uuid.UUID) error
	Remove(ctx context.Context, workspaceID, userID, secretID uuid.UUID) error
	Favorites(ctx context.Context, workspaceID, userID uuid.UUID) ([]SecretAtHand, error)
	// Recent lists the secrets whose values they opened last, as the audit log
	// has them.
	Recent(ctx context.Context, workspaceID, userID uuid.UUID, limit int) ([]SecretAtHand, error)
}

// FavoriteService keeps people's shortcuts to secrets (ADR-091). Every call is
// for the caller's own.
type FavoriteService struct {
	store FavoriteStore
}

// NewFavoriteService returns a FavoriteService.
func NewFavoriteService(store FavoriteStore) *FavoriteService {
	return &FavoriteService{store: store}
}

// AtHand returns the caller's favorites and what they opened last.
func (s *FavoriteService) AtHand(ctx context.Context, workspaceID uuid.UUID) (SecretsAtHand, error) {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return SecretsAtHand{}, err
	}
	favorites, err := s.store.Favorites(ctx, workspaceID, a.UserID)
	if err != nil {
		return SecretsAtHand{}, err
	}
	recent, err := s.store.Recent(ctx, workspaceID, a.UserID, recentSecrets)
	if err != nil {
		return SecretsAtHand{}, err
	}
	return SecretsAtHand{Favorites: favorites, Recent: recent}, nil
}

// Add makes a secret the caller can open one of their favorites.
func (s *FavoriteService) Add(ctx context.Context, workspaceID, secretID uuid.UUID) error {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return err
	}
	return s.store.Add(ctx, workspaceID, a.UserID, secretID)
}

// Remove takes a secret off the caller's favorites, if it was there.
func (s *FavoriteService) Remove(ctx context.Context, workspaceID, secretID uuid.UUID) error {
	a, err := requirePermission(ctx, workspaceID, PermView)
	if err != nil {
		return err
	}
	return s.store.Remove(ctx, workspaceID, a.UserID, secretID)
}
