package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/armanlife/arman-vpn-client/core/internal/accounts"
	"github.com/armanlife/arman-vpn-client/core/internal/config"
	"github.com/armanlife/arman-vpn-client/core/internal/fxa"
	"github.com/armanlife/arman-vpn-client/core/internal/guardian"
	"github.com/armanlife/arman-vpn-client/core/internal/proxy"
)

// CheckAccount refreshes the stored OAuth token and asks Guardian for one
// ProxyPass. The account's existing record and encrypted password are kept.
func CheckAccount(ctx context.Context, paths DataPaths, selector string) (accounts.Account, *accounts.Usage, error) {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return accounts.Account{}, nil, errors.New("an account ID or email is required")
	}
	if err := ctx.Err(); err != nil {
		return accounts.Account{}, nil, err
	}
	lock, err := LockAccountRuntime(paths)
	if err != nil {
		return accounts.Account{}, nil, err
	}
	defer lock.Close()
	cfg, err := config.ReadForManagement(paths.Config)
	if err != nil {
		return accounts.Account{}, nil, err
	}
	store, err := accounts.OpenStore(paths.Dir)
	if err != nil {
		return accounts.Account{}, nil, err
	}
	list, err := store.List()
	if err != nil {
		return accounts.Account{}, nil, err
	}
	var selected accounts.Account
	for _, acc := range list {
		if acc.ID == selector {
			selected = acc
			break
		}
	}
	if selected.ID == "" {
		for _, acc := range list {
			if strings.EqualFold(acc.Email, selector) {
				if selected.ID != "" {
					return accounts.Account{}, nil, fmt.Errorf("more than one account matches %q; use its account ID", selector)
				}
				selected = acc
			}
		}
	}
	if selected.ID == "" {
		return accounts.Account{}, nil, fmt.Errorf("no account matches %q", selector)
	}

	creds, err := store.Credentials(selected.ID)
	if err != nil {
		return accounts.Account{}, nil, err
	}
	if creds.RefreshToken == "" {
		return accounts.Account{}, nil, errors.New("account has no refresh token; sign in again")
	}
	if err := applyConfig(paths, cfg, false); err != nil {
		return selected, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, proxy.PassRenewTimeout)
	defer cancel()
	token, err := fxa.RefreshToken(fxa.WithRequestTimeout(ctx, proxy.APIRequestTimeout), creds.RefreshToken)
	if err != nil {
		return accounts.Account{}, nil, fmt.Errorf("refreshing the stored OAuth token: %w", err)
	}
	if token == nil || strings.TrimSpace(token.AccessToken) == "" {
		return selected, nil, errors.New("refresh response has no access token; stored credentials were kept")
	}

	refreshed := *creds
	refreshed.AccessToken = token.AccessToken
	if token.RefreshToken != "" {
		refreshed.RefreshToken = token.RefreshToken
	}
	if token.Scope != "" {
		refreshed.Scope = token.Scope
	}
	refreshed.ObtainedAt = time.Now()
	refreshed.ExpiresIn = token.ExpiresIn
	if err := store.SaveCredentials(selected.ID, &refreshed); err != nil {
		return accounts.Account{}, nil, fmt.Errorf("saving refreshed OAuth token: %w", err)
	}

	pass, err := guardian.FetchProxyPass(ctx, cfg.Network.GuardianEndpoint, token.AccessToken)
	if err != nil {
		return selected, nil, fmt.Errorf("requesting a Firefox VPN proxy pass: %w", err)
	}
	if pass == nil || pass.Usage == nil {
		return selected, nil, errors.New("proxy pass did not include readable quota data")
	}
	usage := proxy.AccountUsage(pass.Usage)
	if err := store.SaveUsage(selected.ID, usage); err != nil {
		return selected, nil, fmt.Errorf("saving account quota: %w", err)
	}
	selected.Usage = &usage
	return selected, &usage, nil
}
