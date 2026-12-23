package store

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/prorok210/waygate/internal/crypto"
)

// RotateKeyOptions controls master-key rotation behavior.
type RotateKeyOptions struct {
	DryRun bool
}

// RotateTableStats summarizes scanned and re-encrypted values for a single column.
type RotateTableStats struct {
	Scanned        int `json:"scanned"`
	Rotated        int `json:"rotated"`
	AlreadyCurrent int `json:"already_current"`
	LegacyV1Found  int `json:"legacy_v1_found,omitempty"`
}

// RotateKeyReport summarizes an atomic database key-rotation pass.
type RotateKeyReport struct {
	OldKeyID          string                      `json:"old_key_id"`
	NewKeyID          string                      `json:"new_key_id"`
	DryRun            bool                        `json:"dry_run"`
	Columns           map[string]RotateTableStats `json:"columns"`
	TotalScanned      int                         `json:"total_scanned"`
	TotalRotated      int                         `json:"total_rotated"`
	LegacyV1Remaining int                         `json:"legacy_v1_remaining"`
}

type stringIDColumnSpec struct {
	name          string
	selectSQL     string
	updateSQL     string
	aadFn         func(int64) string
	encryptedOnly bool
}

type bytesIDColumnSpec struct {
	name      string
	selectSQL string
	updateSQL string
	aadFn     func(int64) string
	legacyAAD string
}

var rotateStringIDColumns = []stringIDColumnSpec{
	{
		name:      "admins.totp_secret_enc",
		selectSQL: `SELECT id, totp_secret_enc FROM admins WHERE totp_secret_enc <> '' ORDER BY id ASC FOR UPDATE`,
		updateSQL: `UPDATE admins SET totp_secret_enc = $1 WHERE id = $2`,
		aadFn:     AADAdminTOTPSecret,
	},
	{
		name:          "admins.recovery_hashes_json",
		selectSQL:     `SELECT id, recovery_hashes_json FROM admins WHERE recovery_hashes_json <> '' AND recovery_hashes_json <> '[]' ORDER BY id ASC FOR UPDATE`,
		updateSQL:     `UPDATE admins SET recovery_hashes_json = $1 WHERE id = $2`,
		aadFn:         AADAdminRecoveryHashes,
		encryptedOnly: true,
	},
	{
		name:      "providers.config_enc",
		selectSQL: `SELECT id, config_enc FROM providers WHERE config_enc <> '' ORDER BY id ASC FOR UPDATE`,
		updateSQL: `UPDATE providers SET config_enc = $1 WHERE id = $2`,
		aadFn:     AADProviderConfig,
	},
	{
		name:      "nodes.config_template_enc",
		selectSQL: `SELECT id, config_template_enc FROM nodes WHERE config_template_enc <> '' ORDER BY id ASC FOR UPDATE`,
		updateSQL: `UPDATE nodes SET config_template_enc = $1 WHERE id = $2`,
		aadFn:     AADNodeConfigTemplate,
	},
	{
		name:      "nodes.reality_private_key_enc",
		selectSQL: `SELECT id, reality_private_key_enc FROM nodes WHERE reality_private_key_enc <> '' ORDER BY id ASC FOR UPDATE`,
		updateSQL: `UPDATE nodes SET reality_private_key_enc = $1 WHERE id = $2`,
		aadFn:     AADNodeRealityPrivateKey,
	},
	{
		name:      "external_gateways.config_enc",
		selectSQL: `SELECT id, config_enc FROM external_gateways WHERE config_enc <> '' ORDER BY id ASC FOR UPDATE`,
		updateSQL: `UPDATE external_gateways SET config_enc = $1 WHERE id = $2`,
		aadFn:     AADExternalGatewayConfig,
	},
	{
		name:      "event_webhooks.secret_enc",
		selectSQL: `SELECT id, secret_enc FROM event_webhooks WHERE secret_enc <> '' ORDER BY id ASC FOR UPDATE`,
		updateSQL: `UPDATE event_webhooks SET secret_enc = $1 WHERE id = $2`,
		aadFn:     AADEventWebhookSecret,
	},
}

var rotateBytesIDColumns = []bytesIDColumnSpec{
	{
		name:      "subscription_mirrors.key_pem_enc",
		selectSQL: `SELECT id, key_pem_enc FROM subscription_mirrors WHERE key_pem_enc IS NOT NULL AND octet_length(key_pem_enc) > 0 ORDER BY id ASC FOR UPDATE`,
		updateSQL: `UPDATE subscription_mirrors SET key_pem_enc = $1 WHERE id = $2`,
		aadFn:     AADMirrorKeyPEM,
		legacyAAD: LegacyMirrorKeyAAD,
	},
	{
		name:      "node_tls_certs.key_pem_enc",
		selectSQL: `SELECT id, key_pem_enc FROM node_tls_certs WHERE key_pem_enc IS NOT NULL AND octet_length(key_pem_enc) > 0 ORDER BY id ASC FOR UPDATE`,
		updateSQL: `UPDATE node_tls_certs SET key_pem_enc = $1 WHERE id = $2`,
		aadFn:     AADNodeTLSCertKeyPEM,
		legacyAAD: LegacyNodeTLSKeyAAD,
	},
	{
		name:      "acme_accounts.account_key_enc",
		selectSQL: `SELECT id, account_key_enc FROM acme_accounts WHERE account_key_enc IS NOT NULL AND octet_length(account_key_enc) > 0 ORDER BY id ASC FOR UPDATE`,
		updateSQL: `UPDATE acme_accounts SET account_key_enc = $1 WHERE id = $2`,
		aadFn:     AADACMEAccountKey,
		legacyAAD: LegacyACMEAccountKeyAAD,
	},
}

// CountLegacyV1EncryptedRows counts non-empty encrypted rows across all Waygate tables
// that do not yet carry the v2:/WGV2: envelope prefix. It performs read-only aggregate
// queries without locking rows or decrypting secrets.
func (s *Store) CountLegacyV1EncryptedRows(ctx context.Context) (int, map[string]int, error) {
	if s == nil || s.pool == nil {
		return 0, nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	type countSpec struct {
		name  string
		query string
	}
	specs := []countSpec{
		{"admins.totp_secret_enc", `SELECT COUNT(*) FROM admins WHERE totp_secret_enc <> '' AND totp_secret_enc NOT LIKE 'v2:%'`},
		{"admins.recovery_hashes_json", `SELECT COUNT(*) FROM admins WHERE recovery_hashes_json <> '' AND recovery_hashes_json <> '[]' AND recovery_hashes_json NOT LIKE 'v2:%'`},
		{"providers.config_enc", `SELECT COUNT(*) FROM providers WHERE config_enc <> '' AND config_enc NOT LIKE 'v2:%'`},
		{"nodes.config_template_enc", `SELECT COUNT(*) FROM nodes WHERE config_template_enc <> '' AND config_template_enc NOT LIKE 'v2:%'`},
		{"nodes.reality_private_key_enc", `SELECT COUNT(*) FROM nodes WHERE reality_private_key_enc <> '' AND reality_private_key_enc NOT LIKE 'v2:%'`},
		{"external_gateways.config_enc", `SELECT COUNT(*) FROM external_gateways WHERE config_enc <> '' AND config_enc NOT LIKE 'v2:%'`},
		{"event_webhooks.secret_enc", `SELECT COUNT(*) FROM event_webhooks WHERE secret_enc <> '' AND secret_enc NOT LIKE 'v2:%'`},
		{"app_settings.secret_enc", `SELECT COUNT(*) FROM app_settings WHERE secret_enc <> '' AND secret_enc NOT LIKE 'v2:%'`},
		{"subscription_mirrors.key_pem_enc", `SELECT COUNT(*) FROM subscription_mirrors WHERE key_pem_enc IS NOT NULL AND octet_length(key_pem_enc) > 0 AND substring(key_pem_enc from 1 for 5) <> convert_to('WGV2:', 'UTF8')`},
		{"node_tls_certs.key_pem_enc", `SELECT COUNT(*) FROM node_tls_certs WHERE key_pem_enc IS NOT NULL AND octet_length(key_pem_enc) > 0 AND substring(key_pem_enc from 1 for 5) <> convert_to('WGV2:', 'UTF8')`},
		{"acme_accounts.account_key_enc", `SELECT COUNT(*) FROM acme_accounts WHERE account_key_enc IS NOT NULL AND octet_length(account_key_enc) > 0 AND substring(account_key_enc from 1 for 5) <> convert_to('WGV2:', 'UTF8')`},
	}

	byCol := make(map[string]int)
	total := 0
	for _, spec := range specs {
		var n int
		if err := s.pool.QueryRow(ctx, spec.query).Scan(&n); err != nil {
			return 0, nil, mapDBError("store: count legacy v1 "+spec.name, err)
		}
		if n > 0 {
			byCol[spec.name] = n
			total += n
		}
	}
	return total, byCol, nil
}

// RotateEncryptionKey atomically re-encrypts every encrypted column across all Waygate tables
// from oldBox (including legacy v1/raw envelopes) into v2:<newKeyID> envelopes bound to row-level AAD.
// Every re-encrypted value is round-trip decrypted and verified with newBox before commit.
func (s *Store) RotateEncryptionKey(
	ctx context.Context,
	oldBox, newBox *crypto.Box,
	opts RotateKeyOptions,
) (*RotateKeyReport, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("%w: store is not open", ErrInvalidInput)
	}
	if oldBox == nil || newBox == nil {
		return nil, fmt.Errorf("%w: both old and new encryption boxes are required", ErrInvalidInput)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, mapDBError("store: rotate key begin tx", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('waygate:crypto_rotate_key'), hashtext(current_schema()))`); err != nil {
		return nil, mapDBError("store: rotate key advisory lock", err)
	}

	report := &RotateKeyReport{
		OldKeyID: oldBox.KeyID(),
		NewKeyID: newBox.KeyID(),
		DryRun:   opts.DryRun,
		Columns:  make(map[string]RotateTableStats, len(rotateStringIDColumns)+len(rotateBytesIDColumns)+1),
	}

	if err := rotateAllColumnsTx(ctx, tx, oldBox, newBox, opts.DryRun, report); err != nil {
		return nil, err
	}

	if opts.DryRun {
		return report, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, mapDBError("store: rotate key commit", err)
	}
	return report, nil
}

func rotateAllColumnsTx(
	ctx context.Context,
	tx pgx.Tx,
	oldBox, newBox *crypto.Box,
	dryRun bool,
	report *RotateKeyReport,
) error {
	for _, spec := range rotateStringIDColumns {
		stats, err := rotateStringIDColumnTx(ctx, tx, oldBox, newBox, spec, dryRun)
		if err != nil {
			return err
		}
		recordRotateStats(report, spec.name, stats)
	}
	appStats, err := rotateAppSettingsSecretTx(ctx, tx, oldBox, newBox, dryRun)
	if err != nil {
		return err
	}
	recordRotateStats(report, "app_settings.secret_enc", appStats)

	for _, spec := range rotateBytesIDColumns {
		stats, err := rotateBytesIDColumnTx(ctx, tx, oldBox, newBox, spec, dryRun)
		if err != nil {
			return err
		}
		recordRotateStats(report, spec.name, stats)
	}
	return nil
}

func recordRotateStats(report *RotateKeyReport, col string, stats RotateTableStats) {
	report.Columns[col] = stats
	report.TotalScanned += stats.Scanned
	report.TotalRotated += stats.Rotated
	if report.DryRun {
		report.LegacyV1Remaining += stats.LegacyV1Found
	}
}

func rotateStringIDColumnTx(
	ctx context.Context,
	tx pgx.Tx,
	oldBox, newBox *crypto.Box,
	spec stringIDColumnSpec,
	dryRun bool,
) (RotateTableStats, error) {
	type rowItem struct {
		id  int64
		val string
	}
	rows, err := tx.Query(ctx, spec.selectSQL)
	if err != nil {
		return RotateTableStats{}, mapDBError("rotate select "+spec.name, err)
	}
	var items []rowItem
	for rows.Next() {
		var it rowItem
		if scanErr := rows.Scan(&it.id, &it.val); scanErr != nil {
			rows.Close()
			return RotateTableStats{}, mapDBError("rotate scan "+spec.name, scanErr)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return RotateTableStats{}, mapDBError("rotate iterate "+spec.name, err)
	}
	rows.Close()

	var stats RotateTableStats
	for _, it := range items {
		val := strings.TrimSpace(it.val)
		if val == "" || (spec.encryptedOnly && !crypto.IsEncryptedString(val)) {
			continue
		}
		stats.Scanned++
		if _, isV2 := crypto.ParseV2KeyID(val); !isV2 {
			stats.LegacyV1Found++
		}
		reenc, changed, err := reencryptStringValue(oldBox, newBox, val, spec.aadFn(it.id))
		if err != nil {
			return stats, fmt.Errorf("rotate %s row %d: %w", spec.name, it.id, err)
		}
		if !changed {
			stats.AlreadyCurrent++
			continue
		}
		if !dryRun {
			if _, err := tx.Exec(ctx, spec.updateSQL, reenc, it.id); err != nil {
				return stats, mapDBError("rotate update "+spec.name, err)
			}
		}
		stats.Rotated++
	}
	return stats, nil
}

func rotateAppSettingsSecretTx(
	ctx context.Context,
	tx pgx.Tx,
	oldBox, newBox *crypto.Box,
	dryRun bool,
) (RotateTableStats, error) {
	type rowItem struct {
		key string
		val string
	}
	rows, err := tx.Query(ctx, `SELECT key, secret_enc FROM app_settings WHERE secret_enc <> '' ORDER BY key ASC FOR UPDATE`)
	if err != nil {
		return RotateTableStats{}, mapDBError("rotate select app_settings.secret_enc", err)
	}
	var items []rowItem
	for rows.Next() {
		var it rowItem
		if scanErr := rows.Scan(&it.key, &it.val); scanErr != nil {
			rows.Close()
			return RotateTableStats{}, mapDBError("rotate scan app_settings.secret_enc", scanErr)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return RotateTableStats{}, mapDBError("rotate iterate app_settings.secret_enc", err)
	}
	rows.Close()

	var stats RotateTableStats
	for _, it := range items {
		val := strings.TrimSpace(it.val)
		if val == "" {
			continue
		}
		stats.Scanned++
		if _, isV2 := crypto.ParseV2KeyID(val); !isV2 {
			stats.LegacyV1Found++
		}
		reenc, changed, err := reencryptStringValue(oldBox, newBox, val, AADAppSettingSecret(it.key))
		if err != nil {
			return stats, fmt.Errorf("rotate app_settings.secret_enc key %q: %w", it.key, err)
		}
		if !changed {
			stats.AlreadyCurrent++
			continue
		}
		if !dryRun {
			if _, err := tx.Exec(ctx, `UPDATE app_settings SET secret_enc = $1 WHERE key = $2`, reenc, it.key); err != nil {
				return stats, mapDBError("rotate update app_settings.secret_enc", err)
			}
		}
		stats.Rotated++
	}
	return stats, nil
}

func rotateBytesIDColumnTx(
	ctx context.Context,
	tx pgx.Tx,
	oldBox, newBox *crypto.Box,
	spec bytesIDColumnSpec,
	dryRun bool,
) (RotateTableStats, error) {
	type rowItem struct {
		id  int64
		val []byte
	}
	rows, err := tx.Query(ctx, spec.selectSQL)
	if err != nil {
		return RotateTableStats{}, mapDBError("rotate select "+spec.name, err)
	}
	var items []rowItem
	for rows.Next() {
		var it rowItem
		if scanErr := rows.Scan(&it.id, &it.val); scanErr != nil {
			rows.Close()
			return RotateTableStats{}, mapDBError("rotate scan "+spec.name, scanErr)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return RotateTableStats{}, mapDBError("rotate iterate "+spec.name, err)
	}
	rows.Close()

	var stats RotateTableStats
	for _, it := range items {
		if len(it.val) == 0 {
			continue
		}
		stats.Scanned++
		if _, isV2 := crypto.ParseBytesV2KeyID(it.val); !isV2 {
			stats.LegacyV1Found++
		}
		reenc, changed, err := reencryptBytesValue(oldBox, newBox, it.val, spec.aadFn(it.id), spec.legacyAAD)
		if err != nil {
			return stats, fmt.Errorf("rotate %s row %d: %w", spec.name, it.id, err)
		}
		if !changed {
			stats.AlreadyCurrent++
			continue
		}
		if !dryRun {
			if _, err := tx.Exec(ctx, spec.updateSQL, reenc, it.id); err != nil {
				return stats, mapDBError("rotate update "+spec.name, err)
			}
		}
		stats.Rotated++
	}
	return stats, nil
}

func reencryptStringValue(oldBox, newBox *crypto.Box, encoded, aad string) (string, bool, error) {
	if kid, ok := crypto.ParseV2KeyID(encoded); ok && kid == newBox.KeyID() {
		if plain, err := newBox.DecryptStringV2(encoded, aad); err == nil {
			buf := []byte(plain)
			crypto.SecureZero(buf)
			return encoded, false, nil
		}
	}
	plain, err := oldBox.DecryptStringV2(encoded, aad)
	if err != nil {
		plain, err = newBox.DecryptStringV2(encoded, aad)
		if err != nil {
			return "", false, fmt.Errorf("decrypt with old/new keys: %w", err)
		}
	}
	reenc, err := newBox.EncryptStringV2(plain, aad)
	if err != nil {
		return "", false, fmt.Errorf("encrypt with new key: %w", err)
	}
	verified, err := newBox.DecryptStringV2(reenc, aad)
	if err != nil || verified != plain {
		return "", false, fmt.Errorf("round-trip verification failed: %w", err)
	}
	return reenc, true, nil
}

func reencryptBytesValue(oldBox, newBox *crypto.Box, ciphertext []byte, aad, legacyAAD string) ([]byte, bool, error) {
	if kid, ok := crypto.ParseBytesV2KeyID(ciphertext); ok && kid == newBox.KeyID() {
		if plain, err := newBox.DecryptBytesV2(ciphertext, aad, ""); err == nil {
			crypto.SecureZero(plain)
			return ciphertext, false, nil
		}
	}
	plain, err := oldBox.DecryptBytesV2(ciphertext, aad, legacyAAD)
	if err != nil {
		plain, err = newBox.DecryptBytesV2(ciphertext, aad, legacyAAD)
		if err != nil {
			return nil, false, fmt.Errorf("decrypt with old/new keys: %w", err)
		}
	}
	defer crypto.SecureZero(plain)

	reenc, err := newBox.EncryptBytesV2(plain, aad)
	if err != nil {
		return nil, false, fmt.Errorf("encrypt with new key: %w", err)
	}
	verified, err := newBox.DecryptBytesV2(reenc, aad, "")
	if err != nil {
		return nil, false, fmt.Errorf("round-trip verification failed: %w", err)
	}
	defer crypto.SecureZero(verified)
	if !bytes.Equal(verified, plain) {
		return nil, false, fmt.Errorf("round-trip verification mismatch")
	}
	return reenc, true, nil
}
