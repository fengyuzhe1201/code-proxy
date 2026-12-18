package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"code-proxy/modules/account"
	"code-proxy/modules/database"
	"code-proxy/modules/provider"
)

func registerDashboardRoutes(mux *http.ServeMux, db *database.DB, acctMgr *account.Manager, registry *provider.Registry) {
	// API Keys
	mux.HandleFunc("/api/keys", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			listApiKeys(w, db, r.URL.Query().Get("summary") == "1")
		case "POST":
			createApiKey(w, r, db)
		default:
			writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("GET /api/keys/{id}", func(w http.ResponseWriter, r *http.Request) {
		key, err := db.ActiveKey(r.PathValue("id"))
		if err != nil || key == "" {
			writeError(w, "Active key not found", 404)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"key": key})
	})
	for _, route := range []string{"PUT /api/keys/{id}", "DELETE /api/keys/{id}", "POST /api/keys/{id}/reset-session"} {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) { updateKey(w, r, db, registry) })
	}

	// Providers
	mux.HandleFunc("/api/providers", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			listProviders(w, db)
		case "POST":
			createProvider(w, r, db)
		default:
			writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/providers/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path[len("/api/providers/"):]
		if path == "" {
			writeError(w, "Provider ID required", http.StatusBadRequest)
			return
		}

		// GET /api/providers/{type}/models → listar modelos do provider
		if strings.HasSuffix(path, "/models") && r.Method == "GET" {
			providerType := strings.TrimSuffix(path, "/models")
			models := registry.ModelsForProvider(providerType)
			if models == nil {
				writeError(w, "Provider type not found: "+providerType, http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{
				"provider_type": providerType,
				"models":        models,
			})
			return
		}

		id := path
		switch r.Method {
		case "PUT":
			updateProvider(w, r, db, id)
		case "DELETE":
			deleteProvider(w, db, id)
		default:
			writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// Settings
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			getSettings(w, db)
		case "PUT":
			updateSettings(w, r, db)
		default:
			writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// Logs
	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		listLogs(w, r, db)
	})

	// Stats (with optional period query param: 24h, 7d, 30d, 60d)
	mux.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		period := r.URL.Query().Get("period")
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("summary") == "1" {
			json.NewEncoder(w).Encode(db.UsageSummary(period))
			return
		}
		json.NewEncoder(w).Encode(db.GetStatsForPeriod(period))
	})

	// Provider runtime status (CLI available, API categories)
	mux.HandleFunc("/api/providers/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(registry.ProviderStatuses())
	})

	// Dashboard authentication
	mux.HandleFunc("/api/auth/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		hasPassword := db.HasDashboardPassword()
		authenticated := !hasPassword
		if hasPassword {
			token := r.Header.Get("X-Dashboard-Token")
			authenticated = db.ValidateDashboardSession(token)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"has_password":  hasPassword,
			"authenticated": authenticated,
		})
	})

	mux.HandleFunc("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Password string `json:"password"`
		}
		if err := readJSON(r, &req); err != nil {
			writeError(w, "Invalid JSON", http.StatusBadRequest)
			return
		}
		if !db.ValidateDashboardPassword(req.Password) {
			writeError(w, "Invalid password", http.StatusUnauthorized)
			return
		}
		token := db.CreateDashboardSession()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"token": token})
	})

	mux.HandleFunc("/api/auth/password", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "PUT":
			var req struct {
				CurrentPassword string `json:"current_password"`
				NewPassword     string `json:"new_password"`
			}
			if err := readJSON(r, &req); err != nil {
				writeError(w, "Invalid JSON", http.StatusBadRequest)
				return
			}
			// If password exists, validate current
			hadPassword := db.HasDashboardPassword()
			if hadPassword && !db.ValidateDashboardPassword(req.CurrentPassword) {
				writeError(w, "Current password is incorrect", http.StatusUnauthorized)
				return
			}
			if err := db.SetDashboardPassword(req.NewPassword); err != nil {
				writeError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			result := map[string]string{"status": "ok"}
			if !hadPassword && req.NewPassword != "" {
				result["token"] = db.CreateDashboardSession()
			}
			json.NewEncoder(w).Encode(result)
		case "DELETE":
			var req struct {
				CurrentPassword string `json:"current_password"`
			}
			if err := readJSON(r, &req); err != nil {
				writeError(w, "Invalid JSON", http.StatusBadRequest)
				return
			}
			if !db.ValidateDashboardPassword(req.CurrentPassword) {
				writeError(w, "Current password is incorrect", http.StatusUnauthorized)
				return
			}
			if err := db.SetDashboardPassword(""); err != nil {
				writeError(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		default:
			writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// Export / Import
	mux.HandleFunc("/api/export", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		includeLogs := r.URL.Query().Get("logs") == "true"
		data, err := db.Export(includeLogs)
		if err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", "attachment; filename=code-proxy-backup.json")
		json.NewEncoder(w).Encode(data)
	})

	mux.HandleFunc("/api/import", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			writeError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		mode := r.URL.Query().Get("mode")
		if mode == "" {
			mode = "merge"
		}
		if mode != "merge" && mode != "replace" {
			writeError(w, "mode must be 'merge' or 'replace'", http.StatusBadRequest)
			return
		}

		var data database.ExportData
		if err := readJSON(r, &data); err != nil {
			writeError(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
			return
		}

		result, err := db.Import(&data, mode)
		if err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	})

	// Accounts (multi-provider, multi-account)
	registerAccountRoutes(mux, db, acctMgr, registry)

	// Combos (model combos with fallback)
	registerComboRoutes(mux, db)
}

// --- API Keys ---

func updateKey(w http.ResponseWriter, r *http.Request, db *database.DB, registry *provider.Registry) {
	id := r.PathValue("id")
	owner, err := db.KeyOwner(id)
	if err != nil {
		writeError(w, "Key not found", 404)
		return
	}
	// Reset, delete, pause and switching to stateless all discard prior threads.
	var idle time.Duration
	configure := true
	switch r.Method {
	case http.MethodDelete:
		err = db.DeleteApiKey(id)
	case http.MethodPut:
		var req struct {
			IsActive *bool `json:"is_active"`
			database.KeySettings
		}
		if readJSON(r, &req) != nil {
			writeError(w, "Invalid JSON", 400)
			return
		}
		switch {
		case req.IsActive != nil:
			err = db.ToggleApiKey(id, *req.IsActive)
			configure = !*req.IsActive
		case req.Valid():
			err = db.UpdateKeySettings(id, req.KeySettings)
			if req.Mode == "session" {
				idle = time.Duration(req.IdleMinutes) * time.Minute
			}
		default:
			writeError(w, "Expected stateless or session and idle_minutes between 1 and 1440", 400)
			return
		}
	}
	if err != nil {
		writeError(w, err.Error(), 500)
		return
	}
	if configure && registry != nil {
		p, _ := registry.Get("codex-cli")
		if c, ok := p.(*provider.Codex); ok {
			c.ConfigureSessions(owner, idle)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func listApiKeys(w http.ResponseWriter, db *database.DB, summary bool) {
	w.Header().Set("Cache-Control", "no-store")
	if summary {
		keys, err := db.KeySummaries()
		if err != nil {
			writeError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(keys)
		return
	}
	keys, err := db.ListApiKeys()
	if err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if keys == nil {
		keys = []database.ApiKey{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(keys)
}

func createApiKey(w http.ResponseWriter, r *http.Request, db *database.DB) {
	var req struct {
		Name string `json:"name"`
		database.KeySettings
	}
	req.Defaults()
	if err := readJSON(r, &req); err != nil {
		writeError(w, "Invalid JSON", http.StatusBadRequest)
		return
	}
	if req.Name == "" {
		req.Name = "Unnamed Key"
	}

	if !req.Valid() {
		writeError(w, "Invalid session settings", 400)
		return
	}
	key, err := db.CreateConfiguredKey(req.Name, req.KeySettings)
	if err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(key)
}

// --- Providers ---

func listProviders(w http.ResponseWriter, db *database.DB) {
	providers, err := db.ListProviders()
	if err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if providers == nil {
		providers = []database.Provider{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(providers)
}

func createProvider(w http.ResponseWriter, r *http.Request, db *database.DB) {
	var req struct {
		Type   string `json:"type"`
		Name   string `json:"name"`
		Config string `json:"config"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	p, err := db.CreateProvider(req.Type, req.Name, req.Config)
	if err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(p)
}

func updateProvider(w http.ResponseWriter, r *http.Request, db *database.DB, id string) {
	var req struct {
		Name     string `json:"name"`
		Config   string `json:"config"`
		IsActive bool   `json:"is_active"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if err := db.UpdateProvider(id, req.Name, req.Config, req.IsActive); err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func deleteProvider(w http.ResponseWriter, db *database.DB, id string) {
	if err := db.DeleteProvider(id); err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// --- Settings ---

func getSettings(w http.ResponseWriter, db *database.DB) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(db.GetSettings())
}

func updateSettings(w http.ResponseWriter, r *http.Request, db *database.DB) {
	var req map[string]string
	if err := readJSON(r, &req); err != nil {
		writeError(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	for k, v := range req {
		db.SetSetting(k, v)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(db.GetSettings())
}

// --- Logs ---

func listLogs(w http.ResponseWriter, r *http.Request, db *database.DB) {
	limit := 50
	offset := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		limit, _ = strconv.Atoi(l)
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		offset, _ = strconv.Atoi(o)
	}
	if limit > 200 {
		limit = 200
	}

	offset = max(0, offset)
	if limit < 1 {
		limit = 50
	}
	q := r.URL.Query()
	logs, total, err := db.ListLogs(limit, offset, database.LogFilter{
		Period: q.Get("period"), Query: q.Get("q"), KeyID: q.Get("key"), AccountID: q.Get("account"), Slow: q.Get("slow") == "1",
	})
	if err != nil {
		writeError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if logs == nil {
		logs = []database.RequestLog{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"data":   logs,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

// --- Helpers ---

func readJSON(r *http.Request, v any) error {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}
