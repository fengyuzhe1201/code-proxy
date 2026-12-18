package database

import (
	"encoding/json"
	"fmt"
	"time"
)

// ExportData represents the full exportable state of the database
type ExportData struct {
	Version    int               `json:"version"`
	ExportedAt string            `json:"exported_at"`
	Accounts   []Account         `json:"accounts"`
	ApiKeys    []ApiKeyExport    `json:"api_keys"`
	Settings   map[string]string `json:"settings"`
	Combos     []Combo           `json:"combos,omitempty"`
	Logs       []RequestLog      `json:"logs,omitempty"`
}

// ApiKeyExport includes raw key for portability
type ApiKeyExport struct {
	KeySettings
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	KeyRaw    string    `json:"key_raw"`
	KeyHash   string    `json:"key_hash"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// Export returns all data as a portable JSON-serializable struct.
// If includeLogs is true, request_logs are included (can be large).
func (db *DB) Export(includeLogs bool) (*ExportData, error) {
	data := &ExportData{
		Version:    1,
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
	}

	// Accounts
	accounts, err := db.ListAccounts("")
	if err != nil {
		return nil, fmt.Errorf("export accounts: %w", err)
	}
	data.Accounts = accounts

	// API keys (with raw key for re-import)
	rows, err := db.conn.Query(`SELECT id, name, COALESCE(key_raw, ''), key_hash, is_active, created_at,mode,idle_minutes FROM api_keys ORDER BY created_at`)
	if err != nil {
		return nil, fmt.Errorf("export api_keys: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k ApiKeyExport
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyRaw, &k.KeyHash, &k.IsActive, &k.CreatedAt, &k.Mode, &k.IdleMinutes); err != nil {
			return nil, err
		}
		data.ApiKeys = append(data.ApiKeys, k)
	}

	// Settings (all key-value pairs, including dashboard_password hash)
	data.Settings = make(map[string]string)
	srows, err := db.conn.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, fmt.Errorf("export settings: %w", err)
	}
	defer srows.Close()
	for srows.Next() {
		var k, v string
		srows.Scan(&k, &v)
		data.Settings[k] = v
	}

	// Combos
	combos, err := db.ListCombos()
	if err != nil {
		return nil, fmt.Errorf("export combos: %w", err)
	}
	data.Combos = combos

	// Logs (optional)
	if includeLogs {
		lrows, err := db.conn.Query(`
			SELECT id, COALESCE(api_key_id,''), '', provider, model, COALESCE(effort,''),
			       COALESCE(account_id,''), input_tokens, output_tokens,
			       COALESCE(estimated_cost,0), duration_ms, first_text_ms, acquire_ms, worker, created_at
			FROM request_logs ORDER BY created_at
		`)
		if err != nil {
			return nil, fmt.Errorf("export logs: %w", err)
		}
		defer lrows.Close()
		for lrows.Next() {
			var l RequestLog
			if err := lrows.Scan(&l.ID, &l.ApiKeyID, &l.ApiKeyName, &l.Provider, &l.Model, &l.Effort,
				&l.AccountID, &l.InputTokens, &l.OutputTokens, &l.EstimatedCost, &l.DurationMs, &l.FirstTextMs, &l.AcquireMs, &l.Worker, &l.CreatedAt); err != nil {
				return nil, err
			}
			data.Logs = append(data.Logs, l)
		}
	}

	return data, nil
}

// Import restores data from an ExportData struct.
// mode: "merge" (skip existing IDs) or "replace" (wipe + insert).
func (db *DB) Import(data *ExportData, mode string) (*ImportResult, error) {
	if data.Version != 1 {
		return nil, fmt.Errorf("unsupported export version: %d", data.Version)
	}

	if mode != "merge" && mode != "replace" {
		return nil, fmt.Errorf("invalid import mode")
	}
	if data.Settings == nil && mode == "replace" {
		return nil, fmt.Errorf("missing backup settings")
	}
	tx, err := db.conn.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if mode == "replace" {
		for _, table := range []string{"request_logs", "accounts", "api_keys", "settings", "combos"} {
			if _, err := tx.Exec("DELETE FROM " + table); err != nil {
				return nil, err
			}
		}
	}
	result := &ImportResult{}
	insert := func(imported, skipped *int, query string, args ...any) error {
		res, err := tx.Exec(query, args...)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			if mode == "replace" {
				return fmt.Errorf("duplicate or invalid backup record")
			}
			*skipped++
		} else {
			*imported++
		}
		return nil
	}

	// Import accounts
	for _, a := range data.Accounts {
		metadataJSON := "{}"
		if a.Metadata != nil {
			b, _ := json.Marshal(a.Metadata)
			metadataJSON = string(b)
		}
		var expAt interface{}
		if a.ExpiresAt != nil {
			expAt = *a.ExpiresAt
		}

		if err := insert(&result.AccountsImported, &result.AccountsSkipped, `INSERT OR IGNORE INTO accounts (id, provider_type, label, auth_mode, access_token, refresh_token, api_key, expires_at, metadata, is_active, priority, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, a.ProviderType, a.Label, a.AuthMode, a.AccessToken, a.RefreshToken, a.APIKey, expAt, metadataJSON, a.IsActive, a.Priority, a.CreatedAt, a.UpdatedAt,
		); err != nil {
			return nil, err
		}
	}

	// Import API keys
	for _, k := range data.ApiKeys {
		k.Defaults()
		if !k.Valid() {
			if mode == "replace" {
				return nil, fmt.Errorf("invalid key settings")
			}
			result.ApiKeysSkipped++
			continue
		}
		hash := k.KeyHash
		if hash == "" && k.KeyRaw != "" {
			hash = hashKey(k.KeyRaw)
		}
		if err := insert(&result.ApiKeysImported, &result.ApiKeysSkipped, `INSERT OR IGNORE INTO api_keys (id, name, key_hash, key_raw, is_active, created_at,mode,idle_minutes) VALUES (?, ?, ?, ?, ?, ?,?,?)`,
			k.ID, k.Name, hash, k.KeyRaw, k.IsActive, k.CreatedAt, k.Mode, k.IdleMinutes,
		); err != nil {
			return nil, err
		}
	}

	// Import settings
	for key, value := range data.Settings {
		if err := insert(&result.SettingsImported, &result.SettingsSkipped, `INSERT OR IGNORE INTO settings(key,value) VALUES(?,?)`, key, value); err != nil {
			return nil, err
		}
	}

	// Import combos
	for _, c := range data.Combos {
		modelsJSON, _ := json.Marshal(c.Models)
		if err := insert(&result.CombosImported, &result.CombosSkipped, `INSERT OR IGNORE INTO combos (id, name, models, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?)`,
			c.ID, c.Name, string(modelsJSON), c.CreatedAt, c.UpdatedAt,
		); err != nil {
			return nil, err
		}
	}

	// Import logs
	for _, l := range data.Logs {
		if err := insert(&result.LogsImported, &result.LogsSkipped, `INSERT OR IGNORE INTO request_logs (id, api_key_id, provider, model, effort, account_id, input_tokens, output_tokens, estimated_cost, duration_ms, first_text_ms, acquire_ms, worker, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			l.ID, l.ApiKeyID, l.Provider, l.Model, l.Effort, l.AccountID, l.InputTokens, l.OutputTokens, l.EstimatedCost, l.DurationMs, l.FirstTextMs, l.AcquireMs, l.Worker, l.CreatedAt,
		); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// ImportResult summarizes what was imported
type ImportResult struct {
	AccountsImported int `json:"accounts_imported"`
	AccountsSkipped  int `json:"accounts_skipped"`
	ApiKeysImported  int `json:"api_keys_imported"`
	ApiKeysSkipped   int `json:"api_keys_skipped"`
	SettingsImported int `json:"settings_imported"`
	SettingsSkipped  int `json:"settings_skipped"`
	CombosImported   int `json:"combos_imported"`
	CombosSkipped    int `json:"combos_skipped"`
	LogsImported     int `json:"logs_imported"`
	LogsSkipped      int `json:"logs_skipped"`
}
