package service

import (
	"archive/zip"
	"bytes"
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

type BridgeImportResult struct {
	Email   string
	Added   int
	Updated int
}

type BridgeImportError struct {
	Code string
	Err  error
}

func (e *BridgeImportError) Error() string { return e.Err.Error() }
func (e *BridgeImportError) Unwrap() error { return e.Err }

// ImportBridgeAccount imports one official Arman ZIP backup account after
// refreshing its Mozilla token and obtaining a Guardian proxy pass. The ZIP
// reader and Store methods are the same native import primitives used by the
// dashboard; only the source is constrained to one account and its password
// and source secret.key are never copied to this server.
func ImportBridgeAccount(ctx context.Context, paths DataPaths, data []byte) (BridgeImportResult, error) {
	if err := ctx.Err(); err != nil {
		return BridgeImportResult{}, err
	}
	if len(data) == 0 || len(data) > maxBackupSize {
		return BridgeImportResult{}, &BridgeImportError{Code: "invalid_backup", Err: errors.New("the account backup is empty or too large")}
	}
	if err := validateBridgeBackup(data); err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "invalid_backup", Err: err}
	}
	src, _, closeBackup, err := openBackup(paths.Dir, data)
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "invalid_backup", Err: err}
	}
	defer closeBackup()
	list, err := src.List()
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "invalid_backup", Err: err}
	}
	if len(list) != 1 {
		return BridgeImportResult{}, &BridgeImportError{Code: "invalid_backup", Err: errors.New("the transfer must contain exactly one Firefox account")}
	}
	from := list[0]
	if strings.TrimSpace(from.Email) == "" {
		return BridgeImportResult{}, &BridgeImportError{Code: "invalid_backup", Err: errors.New("the transferred account has no email address")}
	}
	creds, err := src.Credentials(from.ID)
	if err != nil || strings.TrimSpace(creds.RefreshToken) == "" {
		if err == nil {
			err = errors.New("the account backup has no Mozilla refresh token")
		}
		return BridgeImportResult{}, &BridgeImportError{Code: "invalid_backup", Err: err}
	}

	cfg, err := config.ReadForManagement(paths.Config)
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "server_config", Err: fmt.Errorf("reading server config: %w", err)}
	}
	if err := applyConfig(paths, cfg, false); err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "server_config", Err: err}
	}
	verifyCtx, cancel := context.WithTimeout(ctx, proxy.PassRenewTimeout)
	defer cancel()
	token, err := fxa.RefreshToken(fxa.WithRequestTimeout(verifyCtx, proxy.APIRequestTimeout), creds.RefreshToken)
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "authentication_failed", Err: fmt.Errorf("Mozilla token verification failed: %w", err)}
	}
	if token == nil || strings.TrimSpace(token.AccessToken) == "" {
		return BridgeImportResult{}, &BridgeImportError{Code: "authentication_failed", Err: errors.New("Mozilla returned no access token for this account")}
	}
	if token.RefreshToken != "" {
		creds.RefreshToken = token.RefreshToken
	}
	creds.AccessToken = token.AccessToken
	if token.Scope != "" {
		creds.Scope = token.Scope
	}
	creds.ObtainedAt = time.Now()
	creds.ExpiresIn = token.ExpiresIn

	pass, err := guardian.FetchProxyPass(verifyCtx, cfg.Network.GuardianEndpoint, token.AccessToken)
	if errors.Is(err, guardian.ErrNotEntitled) {
		if _, activateErr := guardian.Activate(verifyCtx, cfg.Network.GuardianEndpoint, token.AccessToken); activateErr != nil {
			return BridgeImportResult{}, &BridgeImportError{Code: "guardian_rejected", Err: fmt.Errorf("Guardian activation failed: %w", activateErr)}
		}
		pass, err = guardian.FetchProxyPass(verifyCtx, cfg.Network.GuardianEndpoint, token.AccessToken)
	}
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "guardian_rejected", Err: fmt.Errorf("Guardian rejected this account: %w", err)}
	}
	if pass == nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "guardian_rejected", Err: errors.New("Guardian returned no proxy pass for this account")}
	}

	configLock, err := config.LockManagement(paths.Config)
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "server_busy", Err: err}
	}
	defer configLock.Close()
	// Verification may finish at the same time the operator cancels. Do not
	// start changing the native store once the session has been cancelled.
	if err := ctx.Err(); err != nil {
		return BridgeImportResult{}, err
	}
	store, err := accounts.OpenStore(paths.Dir)
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "storage_failed", Err: err}
	}
	acc, created, err := store.Add(from.Email, creds, time.Now())
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "storage_failed", Err: fmt.Errorf("adding account to the native store: %w", err)}
	}
	if from.DeviceID != "" {
		if err := store.SaveDevice(acc.ID, from.DeviceID, from.DeviceToken); err != nil {
			return BridgeImportResult{}, &BridgeImportError{Code: "storage_failed", Err: fmt.Errorf("saving the Firefox device record: %w", err)}
		}
	}
	if pass.Usage != nil {
		if err := store.SaveUsage(acc.ID, proxy.AccountUsage(pass.Usage)); err != nil {
			return BridgeImportResult{}, &BridgeImportError{Code: "storage_failed", Err: fmt.Errorf("saving Guardian quota: %w", err)}
		}
	}
	cfg, err = config.ReadForManagement(paths.Config)
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "server_config", Err: err}
	}
	list, err = store.List()
	if err != nil {
		return BridgeImportResult{}, &BridgeImportError{Code: "storage_failed", Err: err}
	}
	_, orderChanged := ReconcileAccountOrder(&cfg, list)
	if orderChanged {
		if err := config.SetAccountOrderLocked(paths.Config, cfg.Accounts.Order); err != nil {
			return BridgeImportResult{}, &BridgeImportError{Code: "server_config", Err: fmt.Errorf("saving account priority: %w", err)}
		}
	}
	result := BridgeImportResult{Email: acc.Email}
	if created {
		result.Added = 1
	} else {
		result.Updated = 1
	}
	return result, nil
}

// Bound the native ZIP before its temporary store is extracted. The bridge
// exports three small files; a compressed-size limit alone does not bound
// extraction work or reject ambiguous duplicate account records.
func validateBridgeBackup(data []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errors.New("this is not a native Arman ZIP backup")
	}
	if len(zr.File) > 64 {
		return errors.New("the account backup contains too many files")
	}
	var unpacked uint64
	seen := make(map[string]bool)
	for _, f := range zr.File {
		if f.UncompressedSize64 > maxBackupFile || unpacked > maxBackupSize-f.UncompressedSize64 {
			return errors.New("the account backup exceeds the extraction size limit")
		}
		unpacked += f.UncompressedSize64
		name := strings.TrimPrefix(f.Name, "./")
		if strings.Contains(name, "\\") || strings.HasPrefix(name, "/") {
			return errors.New("the account backup contains an invalid file path")
		}
		for _, part := range strings.Split(name, "/") {
			if part == ".." {
				return errors.New("the account backup contains an invalid file path")
			}
		}
		key := name
		if match := backupAccountFile.FindStringSubmatch(name); match != nil {
			key = "accounts/" + match[1]
		}
		if seen[key] {
			return errors.New("the account backup contains a duplicate file")
		}
		seen[key] = true
	}
	return nil
}
