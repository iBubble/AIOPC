package handlers_admin

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type resPGModelStore struct {
	pool *pgxpool.Pool
}

func resNewPGModelStore(d *common.Deps) resProviderStore {
	if !resHasDB(d) {
		return nil
	}
	return &resPGModelStore{pool: d.DB.Pool}
}

func (s *resPGModelStore) GetPolicy(ctx context.Context) (resLlmPolicy, error) {
	p := resDefaultPolicy()
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value FROM system_settings WHERE key='llm_policy'`).Scan(&raw)
	if err != nil {
		if resIsNoRows(err) {
			return p, nil
		}
		return p, err
	}
	_ = json.Unmarshal(raw, &p)
	if strings.TrimSpace(p.DefaultRouteMode) == "" {
		p.DefaultRouteMode = "user_first"
	}
	return p, nil
}

func (s *resPGModelStore) SavePolicy(ctx context.Context, p resLlmPolicy) error {
	raw := resMarshalJSON(p, "{}")
	_, err := s.pool.Exec(ctx, `
		INSERT INTO system_settings(key, value, description, updated_at)
		VALUES('llm_policy', $1::jsonb, '大模型通道覆盖与全局路由策略', NOW())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=NOW()
	`, raw)
	return err
}

func (s *resPGModelStore) ListProviders(ctx context.Context, cardType string) ([]resProviderRecord, error) {
	ct := strings.TrimSpace(cardType)
	rows, err := s.pool.Query(ctx, `
		SELECT id, card_type, display_name, provider_vendor, base_url, model_id, protocol,
		       api_key_encrypted, api_key_masked, is_default, enabled, priority, extra_config,
		       created_at, updated_at
		FROM system_model_providers
		WHERE ($1='' OR card_type=$1)
		ORDER BY card_type ASC, is_default DESC, priority ASC, updated_at DESC
	`, ct)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]resProviderRecord, 0)
	for rows.Next() {
		rec, err := resScanProviderRow(rows)
		if err == nil {
			items = append(items, rec)
		}
	}
	return items, rows.Err()
}

func (s *resPGModelStore) GetProvider(ctx context.Context, id string) (*resProviderRecord, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, card_type, display_name, provider_vendor, base_url, model_id, protocol,
		       api_key_encrypted, api_key_masked, is_default, enabled, priority, extra_config,
		       created_at, updated_at
		FROM system_model_providers WHERE id=$1
	`, id)
	rec, err := resScanProviderRow(row)
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

func resScanProviderRow(row pgx.Row) (resProviderRecord, error) {
	var rec resProviderRecord
	var extraRaw []byte
	err := row.Scan(
		&rec.ID, &rec.CardType, &rec.DisplayName, &rec.ProviderVendor,
		&rec.BaseURL, &rec.ModelID, &rec.Protocol, &rec.APIKeyEncrypted,
		&rec.APIKeyMasked, &rec.IsDefault, &rec.Enabled, &rec.Priority,
		&extraRaw, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}
	rec.HasAPIKey = rec.APIKeyEncrypted != ""
	rec.ExtraConfig = resJSONOr(extraRaw, map[string]any{})
	return rec, nil
}

func (s *resPGModelStore) CreateProvider(ctx context.Context, rec *resProviderRecord) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if rec.IsDefault {
		if _, err := tx.Exec(ctx, `
			UPDATE system_model_providers SET is_default=FALSE, updated_at=NOW()
			WHERE card_type=$1 AND is_default=TRUE
		`, rec.CardType); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO system_model_providers(
			id, card_type, display_name, provider_vendor, base_url, model_id, protocol,
			api_key_encrypted, api_key_masked, is_default, enabled, priority, extra_config
		) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::jsonb)
	`, rec.ID, rec.CardType, rec.DisplayName, rec.ProviderVendor, rec.BaseURL, rec.ModelID,
		rec.Protocol, rec.APIKeyEncrypted, rec.APIKeyMasked, rec.IsDefault, rec.Enabled,
		rec.Priority, resMarshalJSON(rec.ExtraConfig, "{}"))
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *resPGModelStore) UpdateProvider(ctx context.Context, rec *resProviderRecord) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if rec.IsDefault {
		if _, err := tx.Exec(ctx, `
			UPDATE system_model_providers SET is_default=FALSE, updated_at=NOW()
			WHERE card_type=$1 AND id<>$2 AND is_default=TRUE
		`, rec.CardType, rec.ID); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `
		UPDATE system_model_providers
		SET card_type=$2, display_name=$3, provider_vendor=$4, base_url=$5, model_id=$6,
		    protocol=$7, api_key_encrypted=$8, api_key_masked=$9, is_default=$10,
		    enabled=$11, priority=$12, extra_config=$13::jsonb, updated_at=NOW()
		WHERE id=$1
	`, rec.ID, rec.CardType, rec.DisplayName, rec.ProviderVendor, rec.BaseURL, rec.ModelID,
		rec.Protocol, rec.APIKeyEncrypted, rec.APIKeyMasked, rec.IsDefault, rec.Enabled,
		rec.Priority, resMarshalJSON(rec.ExtraConfig, "{}"))
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *resPGModelStore) DeleteProvider(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM system_model_providers WHERE id=$1`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
