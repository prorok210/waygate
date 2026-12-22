package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/sub"
)

func (s *Server) routeSettingsCore(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPut)
		return
	}
	if s.settings == nil {
		writeServiceUnavailable(w, "runtime settings manager is not configured")
		return
	}
	switch r.Method {
	case http.MethodGet:
		dto, err := s.settings.GetCoreSettings(r.Context())
		if err != nil {
			s.writeSettingsError(w, err, "failed to load core settings")
			return
		}
		writeJSON(w, http.StatusOK, dto)
	case http.MethodPut:
		var req UpdateCoreSettingsRequest
		if err := decodeStrictJSONWithLimit(w, r, &req, false, 1<<20); err != nil {
			handleDecodeError(w, err)
			return
		}
		dto, err := s.settings.UpdateCoreSettings(r.Context(), req)
		if err != nil {
			s.writeSettingsError(w, err, "failed to update core settings")
			return
		}
		_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "settings.core.update", "settings", appSettingCoreSettingsKey, map[string]any{
			"default_fingerprint":    dto.DefaultFingerprint,
			"xhttp_path":             dto.XHTTPPath,
			"xhttp_mode":             dto.XHTTPMode,
			"has_clash_template":     dto.ClashTemplate != "",
			"has_singbox_template":   dto.SingboxTemplate != "",
			"has_xray_json_template": dto.XrayJSONTemplate != "",
		})
		s.publishClusterPendingUpdated()
		writeJSON(w, http.StatusOK, dto)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPut)
	}
}

func (s *Server) routeSettingsGeneral(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if s.settings == nil {
		writeServiceUnavailable(w, "runtime settings manager is not configured")
		return
	}
	switch r.Method {
	case http.MethodGet:
		dto, err := s.settings.GetGeneralSettings(r.Context())
		if err != nil {
			s.writeSettingsError(w, err, "failed to load general settings")
			return
		}
		writeJSON(w, http.StatusOK, dto)
	case http.MethodPut:
		var req UpdateGeneralSettingsRequest
		if err := decodeStrictJSON(w, r, &req, false); err != nil {
			handleDecodeError(w, err)
			return
		}
		dto, err := s.settings.UpdateGeneralSettings(r.Context(), req)
		if err != nil {
			s.writeSettingsError(w, err, "failed to update general settings")
			return
		}
		_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "settings.general.update", "settings", appSettingGeneralKey, map[string]any{
			"profile_title":            dto.ProfileTitle,
			"profile_update_hours":     dto.ProfileUpdateHours,
			"sub_base_url":             dto.SubBaseURL,
			"sub_base_url_placeholder": dto.SubBaseURLPlaceholder,
			"sub_mirror_urls":          dto.SubMirrorURLs,
			"sub_prefix_configured":    dto.SubPrefix != "",
		})
		writeJSON(w, http.StatusOK, dto)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPut)
	}
}

func (s *Server) routeSettingsMirrors(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if s.settings == nil {
		writeServiceUnavailable(w, "runtime settings manager is not configured")
		return
	}
	switch r.Method {
	case http.MethodGet:
		dto, err := s.settings.GetMirrorSettings(r.Context())
		if err != nil {
			s.writeSettingsError(w, err, "failed to load mirror settings")
			return
		}
		writeJSON(w, http.StatusOK, dto)
	case http.MethodPut:
		var req UpdateMirrorSettingsRequest
		if err := decodeStrictJSON(w, r, &req, false); err != nil {
			handleDecodeError(w, err)
			return
		}
		dto, err := s.settings.UpdateMirrorSettings(r.Context(), req)
		if err != nil {
			s.writeSettingsError(w, err, "failed to update mirror settings")
			return
		}
		_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "settings.mirrors.update", "settings", appSettingMirrorsKey, map[string]any{
			"zones_count":           len(dto.Zones),
			"subdomain_strategy":    dto.SubdomainStrategy,
			"default_tls_mode":      dto.DefaultTLSMode,
			"default_acme_provider": dto.DefaultACMEProvider,
			"default_auto_dns":      dto.DefaultAutoDNS,
			"default_dns_proxied":   dto.DefaultDNSProxied,
		})
		writeJSON(w, http.StatusOK, dto)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPut)
	}
}

func (s *Server) routeSettingsTelegram(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if s.settings == nil {
		writeServiceUnavailable(w, "runtime settings manager is not configured")
		return
	}
	switch r.Method {
	case http.MethodGet:
		dto, err := s.settings.GetTelegramSettings(r.Context())
		if err != nil {
			s.writeSettingsError(w, err, "failed to load telegram settings")
			return
		}
		writeJSON(w, http.StatusOK, dto)
	case http.MethodPut:
		if !s.requireStepUp(w, ac) {
			return
		}
		var req UpdateTelegramSettingsRequest
		if err := decodeStrictJSON(w, r, &req, false); err != nil {
			handleDecodeError(w, err)
			return
		}
		dto, err := s.settings.UpdateTelegramSettings(r.Context(), req)
		if err != nil {
			s.writeSettingsError(w, err, "failed to update telegram settings")
			return
		}
		_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "settings.telegram.update", "settings", appSettingTelegramKey, map[string]any{
			"enabled":              dto.Enabled,
			"bot_token_configured": dto.BotTokenConfigured,
			"allowed_chat_count":   len(dto.AllowedChatIDs),
			"allowed_user_count":   len(dto.AllowedUserIDs),
			"api_base_url":         dto.APIBaseURL,
		})
		writeJSON(w, http.StatusOK, dto)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPut)
	}
}

func (s *Server) routeSettingsSubscriptionPage(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if s.settings == nil {
		writeServiceUnavailable(w, "runtime settings manager is not configured")
		return
	}
	switch r.Method {
	case http.MethodGet:
		dto, err := s.settings.GetSubscriptionPageSettings(r.Context())
		if err != nil {
			s.writeSettingsError(w, err, "failed to load subscription page settings")
			return
		}
		writeJSON(w, http.StatusOK, dto)
	case http.MethodPut:
		var req sub.PageConfig
		if err := decodeStrictJSON(w, r, &req, false); err != nil {
			handleDecodeError(w, err)
			return
		}
		curPage, curErr := s.settings.GetSubscriptionPageSettings(r.Context())
		if curErr != nil {
			s.writeSettingsError(w, curErr, "failed to load subscription page settings")
			return
		}
		customTemplateTouched := (req.CustomTemplateEnabled && !curPage.CustomTemplateEnabled) ||
			req.CustomTemplateHTML != curPage.CustomTemplateHTML
		if customTemplateTouched && !s.requireStepUp(w, ac) {
			return
		}
		dto, err := s.settings.UpdateSubscriptionPageSettings(r.Context(), req)
		if err != nil {
			s.writeSettingsError(w, err, "failed to update subscription page settings")
			return
		}
		_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "settings.subscription_page.update", "settings", appSettingSubscriptionPageKey, map[string]any{
			"default_lang":            dto.DefaultLang,
			"default_theme":           dto.DefaultTheme,
			"custom_template_enabled": dto.CustomTemplateEnabled,
			"using_template_file":     dto.UsingTemplateFile,
		})
		writeJSON(w, http.StatusOK, dto)
	default:
		writeMethodNotAllowed(w, http.MethodGet, http.MethodPut)
	}
}

func (s *Server) routeSettingsSubscriptionPagePreview(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if s.settings == nil {
		writeServiceUnavailable(w, "runtime settings manager is not configured")
		return
	}

	override, err := decodeOptionalPageConfigPreview(w, r)
	if err != nil {
		handleDecodeError(w, err)
		return
	}

	res, err := s.settings.PreviewSubscriptionPage(r.Context(), override)
	if err != nil {
		s.writeSettingsError(w, err, "failed to render subscription page preview")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func decodeOptionalPageConfigPreview(w http.ResponseWriter, r *http.Request) (*sub.PageConfig, error) {
	if r.Body == nil {
		return nil, nil
	}
	limited := http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, errPayloadTooLarge
		}
		return nil, errInvalidJSON
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("{}")) {
		return nil, nil
	}
	var cfg sub.PageConfig
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return nil, errInvalidJSON
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, errInvalidJSON
	}
	return &cfg, nil
}

func (s *Server) routeSettingsSubscriptionPageReset(w http.ResponseWriter, r *http.Request) {
	ac, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if s.settings == nil {
		writeServiceUnavailable(w, "runtime settings manager is not configured")
		return
	}
	var empty struct{}
	if err := decodeStrictJSON(w, r, &empty, true); err != nil {
		handleDecodeError(w, err)
		return
	}
	dto, err := s.settings.ResetSubscriptionPageSettings(r.Context())
	if err != nil {
		s.writeSettingsError(w, err, "failed to reset subscription page settings")
		return
	}
	_ = s.auth.Audit().Record(r.Context(), ac.Admin.Username, "settings.subscription_page.reset", "settings", appSettingSubscriptionPageKey, map[string]any{
		"using_template_file": dto.UsingTemplateFile,
	})
	writeJSON(w, http.StatusOK, dto)
}

func (s *Server) writeSettingsError(w http.ResponseWriter, err error, fallbackMsg string) {
	switch {
	case errors.Is(err, errSettingsValidation):
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
	case errors.Is(err, auth.ErrEncryptionRequired):
		writeServiceUnavailable(w, "encryption key is not configured for secret settings")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", fallbackMsg)
	}
}
