package sync

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
	"github.com/prorok210/waygate/internal/sub"
)

func TestSubProviderGetHWIDModeAndHandlerEnforcement(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	st := storetest.Open(t)

	user := &store.User{
		Username:    "hwid_enforce_user",
		DisplayName: "HWID Enforce User",
		Status:      "active",
	}
	require.NoError(t, st.CreateUser(ctx, user))

	enforcedSub := &store.Subscription{
		UserID:    user.ID,
		Name:      "enforced-sub",
		XrayEmail: "hwid_enforce_user/enforced",
		VLESSUUID: "11111111-1111-4111-8111-111111111111",
		SubToken:  "tok_sub_provider_hwid_enforce",
		Status:    "active",
		HWIDMode:  store.HWIDModeEnforce,
	}
	require.NoError(t, st.CreateSubscription(ctx, enforcedSub))

	prov, err := NewSubProvider(SubProviderConfig{Store: st})
	require.NoError(t, err)

	mode, err := prov.GetHWIDMode(ctx, enforcedSub.SubToken)
	require.NoError(t, err)
	assert.Equal(t, store.HWIDModeEnforce, mode)

	_, err = prov.GetHWIDMode(ctx, "tok_missing_hwid_mode")
	require.ErrorIs(t, err, sub.ErrNotFound)

	handler, err := sub.NewHandler("s", prov, sub.WithDeviceTracker(prov))
	require.NoError(t, err)

	// Missing X-HWID on non-HTML proxy config format must return 403 in enforce mode.
	recVLESS := httptest.NewRecorder()
	handler.ServeHTTP(recVLESS, httptest.NewRequest(http.MethodGet, "/s/"+enforcedSub.SubToken+"?format=vless", nil))
	assert.Equal(t, http.StatusForbidden, recVLESS.Code)
	assert.Equal(t, sub.HeaderHWID, recVLESS.Header().Get("Vary"))

	// HTML portal remains accessible without X-HWID.
	recHTML := httptest.NewRecorder()
	handler.ServeHTTP(recHTML, httptest.NewRequest(http.MethodGet, "/s/"+enforcedSub.SubToken+"?format=html", nil))
	assert.Equal(t, http.StatusOK, recHTML.Code)
}
