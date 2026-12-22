package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ACMEAccount stores persisted ACME directory account registration metadata
// and its encrypted signer private key.
type ACMEAccount struct {
	ID            int64
	Provider      string
	Email         string
	AccountURL    string
	AccountKeyEnc []byte
	CreatedAt     time.Time
}

// GetACMEAccount fetches an ACME account by directory provider identifier and contact email.
func (s *Store) GetACMEAccount(ctx context.Context, provider, email string) (*ACMEAccount, error) {
	provider = strings.TrimSpace(strings.ToLower(provider))
	email = strings.TrimSpace(strings.ToLower(email))
	if provider == "" {
		return nil, fmt.Errorf("%w: acme provider is required", ErrInvalidInput)
	}
	var out ACMEAccount
	err := s.pool.QueryRow(ctx, `
		SELECT id, provider, email, account_url, account_key_enc, created_at
		FROM acme_accounts
		WHERE provider = $1 AND email = $2`,
		provider, email,
	).Scan(&out.ID, &out.Provider, &out.Email, &out.AccountURL, &out.AccountKeyEnc, &out.CreatedAt)
	if err != nil {
		return nil, mapDBError("get acme account", err)
	}
	out.CreatedAt = utcTime(out.CreatedAt)
	return &out, nil
}

// UpsertACMEAccount creates or updates an ACME account keyed by (provider, email).
func (s *Store) UpsertACMEAccount(ctx context.Context, acct *ACMEAccount) (*ACMEAccount, error) {
	if acct == nil {
		return nil, fmt.Errorf("%w: acme account is required", ErrInvalidInput)
	}
	provider := strings.TrimSpace(strings.ToLower(acct.Provider))
	email := strings.TrimSpace(strings.ToLower(acct.Email))
	if provider == "" {
		return nil, fmt.Errorf("%w: acme provider is required", ErrInvalidInput)
	}
	if len(acct.AccountKeyEnc) == 0 {
		return nil, fmt.Errorf("%w: account_key_enc is required", ErrInvalidInput)
	}

	var out ACMEAccount
	err := s.pool.QueryRow(ctx, `
		INSERT INTO acme_accounts (provider, email, account_url, account_key_enc, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT(provider, email) DO UPDATE SET
			account_url = excluded.account_url,
			account_key_enc = excluded.account_key_enc
		RETURNING id, provider, email, account_url, account_key_enc, created_at`,
		provider, email, strings.TrimSpace(acct.AccountURL), acct.AccountKeyEnc, nowUTC(),
	).Scan(&out.ID, &out.Provider, &out.Email, &out.AccountURL, &out.AccountKeyEnc, &out.CreatedAt)
	if err != nil {
		return nil, mapDBError("upsert acme account", err)
	}
	out.CreatedAt = utcTime(out.CreatedAt)
	return &out, nil
}

// UpsertACMEAccountWithSeal creates or updates an ACME account keyed by (provider, email)
// and seals account_key_enc using the assigned row ID within the same transaction.
func (s *Store) UpsertACMEAccountWithSeal(
	ctx context.Context,
	acct *ACMEAccount,
	sealKey func(accountID int64) ([]byte, error),
) (*ACMEAccount, error) {
	if sealKey == nil {
		return s.UpsertACMEAccount(ctx, acct)
	}
	if acct == nil {
		return nil, fmt.Errorf("%w: acme account is required", ErrInvalidInput)
	}
	provider := strings.TrimSpace(strings.ToLower(acct.Provider))
	email := strings.TrimSpace(strings.ToLower(acct.Email))
	if provider == "" {
		return nil, fmt.Errorf("%w: acme provider is required", ErrInvalidInput)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError("upsert acme account begin tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO acme_accounts (provider, email, account_url, account_key_enc, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT(provider, email) DO UPDATE SET
			account_url = excluded.account_url
		RETURNING id`,
		provider, email, strings.TrimSpace(acct.AccountURL), []byte{0}, nowUTC(),
	).Scan(&id); err != nil {
		return nil, mapDBError("upsert acme account", err)
	}

	encKey, err := sealKey(id)
	if err != nil {
		return nil, err
	}
	if len(encKey) == 0 {
		return nil, fmt.Errorf("%w: sealed account_key_enc is required", ErrInvalidInput)
	}

	var out ACMEAccount
	if err := tx.QueryRow(ctx, `
		UPDATE acme_accounts
		SET account_key_enc = $1
		WHERE id = $2
		RETURNING id, provider, email, account_url, account_key_enc, created_at`,
		encKey, id,
	).Scan(&out.ID, &out.Provider, &out.Email, &out.AccountURL, &out.AccountKeyEnc, &out.CreatedAt); err != nil {
		return nil, mapDBError("upsert acme account seal key", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError("upsert acme account commit", err)
	}
	out.CreatedAt = utcTime(out.CreatedAt)
	return &out, nil
}
