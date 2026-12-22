package keyprovider

import (
	"context"
	"fmt"
	"os"
	"time"
)

// Timeout bounds opening the keys at startup, retries included.
const Timeout = 45 * time.Second

// FromEnv returns the providers, set up from the environment (ENV_VARS.md
// §3.5). Each is built when an entry first needs it.
func FromEnv() Providers {
	built := map[string]Provider{}
	return func(ctx context.Context, name string) (Provider, error) {
		if p, ok := built[name]; ok {
			return p, nil
		}
		var p Provider
		var err error
		switch name {
		case AWSKMS:
			p, err = newAWS(ctx, os.Getenv)
		case GoogleKMS:
			p, err = newGoogle(ctx)
		case VaultTransit:
			p, err = newVault(ctx, os.Getenv)
		default:
			err = fmt.Errorf("%w: the provider must be %s, %s or %s", ErrEntry, AWSKMS, GoogleKMS, VaultTransit)
		}
		if err != nil {
			return nil, err
		}
		built[name] = p
		return p, nil
	}
}
