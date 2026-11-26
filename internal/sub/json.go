package sub

import (
	"encoding/json"
	"fmt"
	"time"
)

// JSONDeepLink describes a client deep-link entry in JSON subscription metadata.
type JSONDeepLink struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// JSONPayload represents the sanitized read-only ?format=json metadata response.
type JSONPayload struct {
	Title             string           `json:"title"`
	Subtitle          string           `json:"subtitle"`
	SupportURL        string           `json:"support_url"`
	Announcement      string           `json:"announcement"`
	Username          string           `json:"username"`
	OwnerDisplayName  string           `json:"owner_display_name"`
	SubscriptionName  string           `json:"subscription_name"`
	Status            string           `json:"status"`
	IsActive          bool             `json:"is_active"`
	TrafficUsedBytes  int64            `json:"traffic_used_bytes"`
	TrafficLimitBytes int64            `json:"traffic_limit_bytes"`
	ExpireAt          *time.Time       `json:"expire_at"`
	SubscriptionURL   string           `json:"subscription_url,omitempty"`
	Formats           *HTMLFormatLinks `json:"formats,omitempty"`
	DeepLinks         []JSONDeepLink   `json:"deep_links,omitempty"`
	Endpoints         []string         `json:"endpoints,omitempty"`
	DefaultLang       string           `json:"default_lang"`
	DefaultTheme      string           `json:"default_theme"`
	EnabledApps       []string         `json:"enabled_apps"`
}

// RenderJSON renders sanitized read-only subscription metadata as JSON at time.Now().
func RenderJSON(p *Profile) ([]byte, error) {
	return RenderJSONAt(p, time.Now())
}

// RenderJSONAt renders sanitized read-only subscription metadata as JSON at time now.
// When the profile is inactive, subscription_url, formats, deep_links, and endpoints are omitted.
func RenderJSONAt(p *Profile, now time.Time) ([]byte, error) {
	if p == nil {
		return nil, ErrInvalidProfile
	}
	pageCfg, err := effectivePageConfig(p)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidProfile, err)
	}

	status := EffectiveStatus(p, now)
	isActive := status == StatusActive
	title := effectivePageTitle(p, pageCfg)

	var expireAt *time.Time
	if p.ExpireAt != nil && !p.ExpireAt.IsZero() {
		utc := p.ExpireAt.UTC()
		expireAt = &utc
	}

	used := p.TrafficUsedBytes
	if used < 0 {
		used = 0
	}
	limit := p.TrafficLimitBytes
	if limit < 0 {
		limit = 0
	}

	payload := JSONPayload{
		Title:             title,
		Subtitle:          pageCfg.Subtitle,
		SupportURL:        pageCfg.SupportURL,
		Announcement:      pageCfg.Announcement,
		Username:          p.Username,
		OwnerDisplayName:  p.OwnerDisplayName,
		SubscriptionName:  p.SubscriptionName,
		Status:            string(status),
		IsActive:          isActive,
		TrafficUsedBytes:  used,
		TrafficLimitBytes: limit,
		ExpireAt:          expireAt,
		DefaultLang:       pageCfg.DefaultLang,
		DefaultTheme:      pageCfg.DefaultTheme,
		EnabledApps:       append([]string(nil), pageCfg.EnabledApps...),
	}

	if isActive {
		if err := populateActiveJSONPayload(&payload, p, title, pageCfg.EnabledApps, now); err != nil {
			return nil, err
		}
	}

	out, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func populateActiveJSONPayload(payload *JSONPayload, p *Profile, title string, enabledApps []string, now time.Time) error {
	formats := defaultHTMLFormatLinks()
	payload.Formats = &formats

	if p.SubscriptionURL != "" {
		cleanURL, err := validateSubscriptionURL(p.SubscriptionURL)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidProfile, err)
		}
		payload.SubscriptionURL = cleanURL
		links := buildClientDeepLinks(cleanURL, title, enabledApps)
		if len(links) > 0 {
			jsonLinks := make([]JSONDeepLink, len(links))
			for i, l := range links {
				jsonLinks[i] = JSONDeepLink{
					ID:   l.ID,
					Name: l.Name,
					URL:  string(l.URL),
				}
			}
			payload.DeepLinks = jsonLinks
		}
	}

	if len(p.Endpoints) > 0 {
		eps, err := normalizeProfileEndpoints(p, now)
		if err != nil {
			return err
		}
		labels := make([]string, len(eps))
		for i, ep := range eps {
			labels[i] = ep.label
		}
		payload.Endpoints = labels
	}
	return nil
}
