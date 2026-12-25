package server

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/auth"
	"github.com/prorok210/waygate/internal/crypto"
	"github.com/prorok210/waygate/internal/store"
	"github.com/prorok210/waygate/internal/store/storetest"
)

const (
	testPasskeyRPID   = "example.com"
	testPasskeyOrigin = "https://panel.example.com"
)

// softAuthenticator is a minimal pure-Go FIDO2 virtual authenticator for ECDSA P-256 ("none" attestation).
type softAuthenticator struct {
	key        *ecdsa.PrivateKey
	credID     []byte
	userHandle []byte
	rpID       string
	signCount  uint32
}

func newSoftAuthenticator(t *testing.T) *softAuthenticator {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	credID := make([]byte, 32)
	_, err = rand.Read(credID)
	require.NoError(t, err)
	return &softAuthenticator{
		key:       key,
		credID:    credID,
		rpID:      testPasskeyRPID,
		signCount: 0,
	}
}

func cborUint(major byte, v uint64) []byte {
	hdr := major << 5
	switch {
	case v < 24:
		return []byte{hdr | byte(v)}
	case v <= 0xff:
		return []byte{hdr | 24, byte(v)}
	case v <= 0xffff:
		b := make([]byte, 3)
		b[0] = hdr | 25
		binary.BigEndian.PutUint16(b[1:], uint16(v))
		return b
	default:
		b := make([]byte, 5)
		b[0] = hdr | 26
		binary.BigEndian.PutUint32(b[1:], uint32(v))
		return b
	}
}

func cborNegInt(v int64) []byte {
	return cborUint(1, uint64(-1-v))
}

func cborBytes(b []byte) []byte {
	return append(cborUint(2, uint64(len(b))), b...)
}

func cborText(s string) []byte {
	return append(cborUint(3, uint64(len(s))), []byte(s)...)
}

func encodeCOSEES256(t *testing.T, pub *ecdsa.PublicKey) []byte {
	t.Helper()
	uncompressed, err := pub.Bytes()
	require.NoError(t, err)
	require.Len(t, uncompressed, 65)
	xBytes := uncompressed[1:33]
	yBytes := uncompressed[33:65]
	var out bytes.Buffer
	out.Write(cborUint(5, 5)) // map(5)
	out.Write(cborUint(0, 1)) // kty: EC2 (2)
	out.Write(cborUint(0, 2))
	out.Write(cborUint(0, 3)) // alg: ES256 (-7)
	out.Write(cborNegInt(-7))
	out.Write(cborNegInt(-1)) // crv: P-256 (1)
	out.Write(cborUint(0, 1))
	out.Write(cborNegInt(-2)) // x
	out.Write(cborBytes(xBytes))
	out.Write(cborNegInt(-3)) // y
	out.Write(cborBytes(yBytes))
	return out.Bytes()
}

func (a *softAuthenticator) makeCredential(t *testing.T, challengeB64, origin string, userHandle []byte) map[string]any {
	t.Helper()
	a.userHandle = append([]byte(nil), userHandle...)
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   challengeB64,
		"origin":      origin,
		"crossOrigin": false,
	})
	require.NoError(t, err)

	rpHash := sha256.Sum256([]byte(a.rpID))
	// Flags: UP (0x01) | UV (0x04) | BE (0x08) | BS (0x10) | AT (0x40)
	flags := byte(0x01 | 0x04 | 0x08 | 0x10 | 0x40)
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(flags)
	_ = binary.Write(&authData, binary.BigEndian, a.signCount)
	authData.Write(make([]byte, 16)) // AAGUID
	_ = binary.Write(&authData, binary.BigEndian, uint16(len(a.credID)))
	authData.Write(a.credID)
	authData.Write(encodeCOSEES256(t, &a.key.PublicKey))

	var attObj bytes.Buffer
	attObj.Write(cborUint(5, 3)) // map(3)
	attObj.Write(cborText("fmt"))
	attObj.Write(cborText("none"))
	attObj.Write(cborText("attStmt"))
	attObj.Write(cborUint(5, 0)) // empty map
	attObj.Write(cborText("authData"))
	attObj.Write(cborBytes(authData.Bytes()))

	enc := base64.RawURLEncoding.EncodeToString
	return map[string]any{
		"id":    enc(a.credID),
		"rawId": enc(a.credID),
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    enc(clientData),
			"attestationObject": enc(attObj.Bytes()),
			"transports":        []string{"internal", "hybrid"},
		},
	}
}

func (a *softAuthenticator) makeAssertion(t *testing.T, challengeB64, origin string, nextSignCount uint32) map[string]any {
	t.Helper()
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   challengeB64,
		"origin":      origin,
		"crossOrigin": false,
	})
	require.NoError(t, err)

	rpHash := sha256.Sum256([]byte(a.rpID))
	// Flags: UP (0x01) | UV (0x04) | BE (0x08) | BS (0x10)
	flags := byte(0x01 | 0x04 | 0x08 | 0x10)
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(flags)
	_ = binary.Write(&authData, binary.BigEndian, nextSignCount)

	clientHash := sha256.Sum256(clientData)
	var signed bytes.Buffer
	signed.Write(authData.Bytes())
	signed.Write(clientHash[:])
	digest := sha256.Sum256(signed.Bytes())
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	require.NoError(t, err)

	a.signCount = nextSignCount
	enc := base64.RawURLEncoding.EncodeToString
	return map[string]any{
		"id":    enc(a.credID),
		"rawId": enc(a.credID),
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    enc(clientData),
			"authenticatorData": enc(authData.Bytes()),
			"signature":         enc(sig),
			"userHandle":        enc(a.userHandle),
		},
	}
}

func newPasskeyTestEnv(t *testing.T, opts ...func(*Config)) *testEnv {
	t.Helper()
	st := storetest.Open(t)

	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	env := &testEnv{
		st:  st,
		box: box,
		now: now,
	}
	nowFn := func() time.Time { return env.now }
	authMgr, err := auth.NewManager(auth.ManagerConfig{
		Store:             st,
		Cipher:            box,
		WebAuthnRPID:      testPasskeyRPID,
		WebAuthnRPOrigins: []string{testPasskeyOrigin},
		WebAuthnRPName:    "Waygate Test",
		Now:               nowFn,
	})
	require.NoError(t, err)
	cfg := Config{
		Store:         st,
		Auth:          authMgr,
		Cipher:        box,
		SecureCookies: auth.SecureCookiesAuto,
		RateLimiter: auth.NewRateLimiter(auth.RateLimiterConfig{
			Limit:      100,
			Window:     time.Minute,
			MaxEntries: 128,
			Now:        nowFn,
		}),
		Now: nowFn,
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	srv, err := New(cfg)
	require.NoError(t, err)
	env.srv = srv
	return env
}

func doPasskeyPublicReq(env *testEnv, path string, body any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, testPasskeyOrigin+path, bytes.NewReader(raw))
	req.RemoteAddr = "198.51.100.42:54321"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", testPasskeyOrigin)
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	return rec
}

func TestPasskeysDisabledWhenUnconfigured(t *testing.T) {
	t.Parallel()
	env := newTestEnv(t)
	_, sess := createAdminSessionWithRole(t, env, "no-pk-owner", "StrongPass#123456", auth.RoleOwner)

	healthRec := env.doReq(http.MethodGet, "/api/v1/health", nil, nil)
	require.Equal(t, http.StatusOK, healthRec.Code)
	var health HealthResponse
	require.NoError(t, json.Unmarshal(healthRec.Body.Bytes(), &health))
	assert.False(t, health.PasskeysEnabled)

	meRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, sess)
	require.Equal(t, http.StatusOK, meRec.Code)
	var me MeResponse
	require.NoError(t, json.Unmarshal(meRec.Body.Bytes(), &me))
	assert.False(t, me.PasskeysEnabled)
	assert.Equal(t, 0, me.PasskeysCount)

	beginLogin := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/login/begin", map[string]any{}, nil)
	require.Equal(t, http.StatusServiceUnavailable, beginLogin.Code)
	assert.Contains(t, beginLogin.Body.String(), "passkeys_disabled")

	listRec := env.doReq(http.MethodGet, "/api/v1/auth/passkeys", nil, sess)
	require.Equal(t, http.StatusOK, listRec.Code)
	assert.Contains(t, listRec.Body.String(), `"items":[]`)
}

func TestPasskeysFullLifecycleSecurityAndPATDenial(t *testing.T) {
	t.Parallel()
	env := newPasskeyTestEnv(t)
	pwd := "StrongPass#123456"
	owner, ownerSess := createAdminSessionWithRole(t, env, "pk-owner", pwd, auth.RoleOwner)
	_, otherSess := createAdminSessionWithRole(t, env, "pk-other", pwd, auth.RoleOperator)

	// Health reports passkeys enabled.
	healthRec := env.doReq(http.MethodGet, "/api/v1/health", nil, nil)
	require.Equal(t, http.StatusOK, healthRec.Code)
	var health HealthResponse
	require.NoError(t, json.Unmarshal(healthRec.Body.Bytes(), &health))
	assert.True(t, health.PasskeysEnabled)

	// Register begin requires step-up.
	noStepUp := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, ownerSess)
	require.Equal(t, http.StatusForbidden, noStepUp.Code)
	assert.Contains(t, noStepUp.Body.String(), "step_up_required")

	// Elevate owner session.
	suRec := env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": pwd}, ownerSess)
	require.Equal(t, http.StatusOK, suRec.Code)

	// Begin registration.
	regBeginRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, ownerSess)
	require.Equal(t, http.StatusOK, regBeginRec.Code)
	assert.Equal(t, "no-store", regBeginRec.Header().Get("Cache-Control"))
	var regBegin struct {
		ChallengeToken string `json:"challenge_token"`
		Options        struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
				User      struct {
					ID string `json:"id"`
				} `json:"user"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	require.NoError(t, json.Unmarshal(regBeginRec.Body.Bytes(), &regBegin))
	userHandle, err := base64.RawURLEncoding.DecodeString(regBegin.Options.PublicKey.User.ID)
	require.NoError(t, err)

	// Wrong-origin registration is rejected AND consumes challenge (replay impossible).
	authDev := newSoftAuthenticator(t)
	badCred := authDev.makeCredential(t, regBegin.Options.PublicKey.Challenge, "https://other.example.com", userHandle)
	badRegRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/finish", map[string]any{
		"challenge_token": regBegin.ChallengeToken,
		"label":           "Evil Origin Key",
		"credential":      badCred,
	}, ownerSess)
	require.Equal(t, http.StatusBadRequest, badRegRec.Code)

	// Replaying the same challenge token fails.
	goodCred := authDev.makeCredential(t, regBegin.Options.PublicKey.Challenge, testPasskeyOrigin, userHandle)
	replayReg := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/finish", map[string]any{
		"challenge_token": regBegin.ChallengeToken,
		"label":           "Replay Attempt",
		"credential":      goodCred,
	}, ownerSess)
	require.Equal(t, http.StatusBadRequest, replayReg.Code)
	assert.Contains(t, replayReg.Body.String(), "invalid_challenge")

	// Valid registration succeeds.
	regBeginRec2 := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, ownerSess)
	require.Equal(t, http.StatusOK, regBeginRec2.Code)
	require.NoError(t, json.Unmarshal(regBeginRec2.Body.Bytes(), &regBegin))
	goodCred2 := authDev.makeCredential(t, regBegin.Options.PublicKey.Challenge, testPasskeyOrigin, userHandle)
	regFinishRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/finish", map[string]any{
		"challenge_token": regBegin.ChallengeToken,
		"label":           "Hardware Key 1",
		"credential":      goodCred2,
	}, ownerSess)
	require.Equal(t, http.StatusCreated, regFinishRec.Code)
	var created PasskeyDTO
	require.NoError(t, json.Unmarshal(regFinishRec.Body.Bytes(), &created))
	assert.Equal(t, "Hardware Key 1", created.Label)
	assert.True(t, created.BackupEligible)
	assert.True(t, created.BackupState)

	// List passkeys never exposes public_key or credential_id.
	listRec := env.doReq(http.MethodGet, "/api/v1/auth/passkeys", nil, ownerSess)
	require.Equal(t, http.StatusOK, listRec.Code)
	assert.NotContains(t, listRec.Body.String(), "public_key")
	assert.NotContains(t, listRec.Body.String(), "credential_id")
	assert.Contains(t, listRec.Body.String(), "Hardware Key 1")

	// MeResponse reports passkeys_enabled and passkeys_count = 1.
	meRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, ownerSess)
	require.Equal(t, http.StatusOK, meRec.Code)
	var me MeResponse
	require.NoError(t, json.Unmarshal(meRec.Body.Bytes(), &me))
	assert.True(t, me.PasskeysEnabled)
	assert.Equal(t, 1, me.PasskeysCount)

	// Passwordless login flow succeeds and sets session + CSRF cookies.
	loginBeginRec := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/begin", map[string]any{})
	require.Equal(t, http.StatusOK, loginBeginRec.Code)
	var loginBegin struct {
		ChallengeToken string `json:"challenge_token"`
		Options        struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	require.NoError(t, json.Unmarshal(loginBeginRec.Body.Bytes(), &loginBegin))

	// Wrong-origin login assertion is rejected with 401.
	badAssertion := authDev.makeAssertion(t, loginBegin.Options.PublicKey.Challenge, "https://phishing.example.com", 1)
	badLoginRec := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_token": loginBegin.ChallengeToken,
		"credential":      badAssertion,
	})
	require.Equal(t, http.StatusUnauthorized, badLoginRec.Code)

	// Fresh login assertion with sign_count=5 succeeds.
	loginBeginRec2 := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/begin", map[string]any{})
	require.Equal(t, http.StatusOK, loginBeginRec2.Code)
	require.NoError(t, json.Unmarshal(loginBeginRec2.Body.Bytes(), &loginBegin))
	validAssertion := authDev.makeAssertion(t, loginBegin.Options.PublicKey.Challenge, testPasskeyOrigin, 5)
	loginFinishRec := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_token": loginBegin.ChallengeToken,
		"credential":      validAssertion,
	})
	require.Equal(t, http.StatusOK, loginFinishRec.Code)
	var loginResp LoginResponse
	require.NoError(t, json.Unmarshal(loginFinishRec.Body.Bytes(), &loginResp))
	assert.True(t, loginResp.Authenticated)
	require.NotNil(t, loginResp.Admin)
	assert.Equal(t, owner.ID, loginResp.Admin.ID)
	assert.NotEmpty(t, loginResp.CSRFToken)

	// Verify session + CSRF cookie attributes directly.
	var hasSessionCookie, hasCSRFCookie bool
	for _, c := range loginFinishRec.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			hasSessionCookie = true
			assert.True(t, c.HttpOnly)
			assert.Equal(t, http.SameSiteStrictMode, c.SameSite)
		}
		if c.Name == auth.CSRFCookieName {
			hasCSRFCookie = true
			assert.Equal(t, loginResp.CSRFToken, c.Value)
			assert.Equal(t, http.SameSiteStrictMode, c.SameSite)
		}
	}
	assert.True(t, hasSessionCookie)
	assert.True(t, hasCSRFCookie)

	// Verify persisted sign_count = 5 and non-nil last_used_at in PostgreSQL.
	storedCreds, err := env.st.ListWebAuthnCredentialsByAdminID(context.Background(), owner.ID)
	require.NoError(t, err)
	require.Len(t, storedCreds, 1)
	assert.Equal(t, uint32(5), storedCreds[0].SignCount)
	require.NotNil(t, storedCreds[0].LastUsedAt)

	// Replaying login finish fails.
	replayLogin := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_token": loginBegin.ChallengeToken,
		"credential":      validAssertion,
	})
	require.Equal(t, http.StatusUnauthorized, replayLogin.Code)
	assert.Contains(t, replayLogin.Body.String(), "invalid_challenge")

	// Sign-count regression (3 <= stored 5) is rejected as clone warning.
	cloneBegin := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/begin", map[string]any{})
	require.Equal(t, http.StatusOK, cloneBegin.Code)
	require.NoError(t, json.Unmarshal(cloneBegin.Body.Bytes(), &loginBegin))
	cloneAssertion := authDev.makeAssertion(t, loginBegin.Options.PublicKey.Challenge, testPasskeyOrigin, 3)
	cloneFinish := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_token": loginBegin.ChallengeToken,
		"credential":      cloneAssertion,
	})
	require.Equal(t, http.StatusUnauthorized, cloneFinish.Code)
	assert.Contains(t, cloneFinish.Body.String(), "passkey_clone_detected")

	// Passkey login with UV=true grants the step-up grace window immediately (no double-prompt).
	newSess := updateSessionFromCookies(&clientSession{}, loginFinishRec)
	passkeyMeRec := env.doReq(http.MethodGet, "/api/v1/auth/me", nil, newSess)
	require.Equal(t, http.StatusOK, passkeyMeRec.Code)
	var passkeyMe MeResponse
	require.NoError(t, json.Unmarshal(passkeyMeRec.Body.Bytes(), &passkeyMe))
	assert.Positive(t, passkeyMe.ElevatedSecondsRemaining)
	require.NotNil(t, passkeyMe.ElevatedUntil)

	// 1-touch step-up on the new passkey session updates step_up_expires_at.
	suBeginRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/begin", map[string]any{}, newSess)
	require.Equal(t, http.StatusOK, suBeginRec.Code)
	var suBegin struct {
		ChallengeToken string `json:"challenge_token"`
		Options        struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	require.NoError(t, json.Unmarshal(suBeginRec.Body.Bytes(), &suBegin))
	suAssertion := authDev.makeAssertion(t, suBegin.Options.PublicKey.Challenge, testPasskeyOrigin, 6)
	suFinishRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/finish", map[string]any{
		"challenge_token": suBegin.ChallengeToken,
		"credential":      suAssertion,
	}, newSess)
	require.Equal(t, http.StatusOK, suFinishRec.Code)
	var suResp StepUpResponse
	require.NoError(t, json.Unmarshal(suFinishRec.Body.Bytes(), &suResp))
	assert.True(t, suResp.OK)
	assert.Positive(t, suResp.ElevatedSecondsRemaining)

	// Verify persisted sign_count incremented to 6 after step-up.
	storedCreds, err = env.st.ListWebAuthnCredentialsByAdminID(context.Background(), owner.ID)
	require.NoError(t, err)
	require.Len(t, storedCreds, 1)
	assert.Equal(t, uint32(6), storedCreds[0].SignCount)

	// Expired challenge rejection (advance clock past 5m TTL).
	expBegin := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/begin", map[string]any{}, newSess)
	require.Equal(t, http.StatusOK, expBegin.Code)
	require.NoError(t, json.Unmarshal(expBegin.Body.Bytes(), &suBegin))
	expAssertion := authDev.makeAssertion(t, suBegin.Options.PublicKey.Challenge, testPasskeyOrigin, 7)
	env.now = env.now.Add(6 * time.Minute)
	expFinish := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/finish", map[string]any{
		"challenge_token": suBegin.ChallengeToken,
		"credential":      expAssertion,
	}, newSess)
	require.Equal(t, http.StatusBadRequest, expFinish.Code)
	assert.Contains(t, expFinish.Body.String(), "invalid_challenge")
	// Refresh session expiry clock back to active window for remaining assertions.
	env.now = env.now.Add(-6 * time.Minute)

	// Wrong-session step-up challenge binding fails with 400 invalid_challenge.
	wrongSessBegin := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/begin", map[string]any{}, ownerSess)
	require.Equal(t, http.StatusOK, wrongSessBegin.Code)
	require.NoError(t, json.Unmarshal(wrongSessBegin.Body.Bytes(), &suBegin))
	wrongSessFinish := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/finish", map[string]any{
		"challenge_token": suBegin.ChallengeToken,
		"credential":      authDev.makeAssertion(t, suBegin.Options.PublicKey.Challenge, testPasskeyOrigin, 8),
	}, newSess)
	require.Equal(t, http.StatusBadRequest, wrongSessFinish.Code)
	assert.Contains(t, wrongSessFinish.Body.String(), "invalid_challenge")

	// Delete without active step-up returns 403 step_up_required.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/auth/step-up/lock", map[string]any{}, newSess).Code)
	noSuDel := env.doReq(http.MethodDelete, "/api/v1/auth/passkeys/"+itoa64(created.ID), nil, newSess)
	require.Equal(t, http.StatusForbidden, noSuDel.Code)
	assert.Contains(t, noSuDel.Body.String(), "step_up_required")
	// Re-elevate via password for subsequent deletion.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": pwd}, newSess).Code)

	// Ownership enforcement: other admin cannot delete owner's passkey even after stepping up.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": pwd}, otherSess).Code)
	crossDel := env.doReq(http.MethodDelete, "/api/v1/auth/passkeys/"+itoa64(created.ID), nil, otherSess)
	require.Equal(t, http.StatusNotFound, crossDel.Code)

	// Every authenticated passkey endpoint strictly denies PATs with 403 + audit event.
	rawPAT, _, err := env.srv.Auth().CreateAPIToken(context.Background(), auth.CreateAPITokenParams{
		AdminID: owner.ID,
		Actor:   owner.Username,
		Name:    "pk-pat-test",
		Scopes:  []string{auth.ScopeReadNodes, auth.ScopeWriteNodes},
	})
	require.NoError(t, err)
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/auth/passkeys"},
		{http.MethodDelete, "/api/v1/auth/passkeys/" + itoa64(created.ID)},
		{http.MethodPost, "/api/v1/auth/passkeys/register/begin"},
		{http.MethodPost, "/api/v1/auth/passkeys/register/finish"},
		{http.MethodPost, "/api/v1/auth/passkeys/step-up/begin"},
		{http.MethodPost, "/api/v1/auth/passkeys/step-up/finish"},
	} {
		rec := env.doBearer(tc.method, tc.path, rawPAT, map[string]any{})
		assert.Equal(t, http.StatusForbidden, rec.Code, "expected PAT 403 on %s %s", tc.method, tc.path)
	}

	// Owner can delete own passkey when elevated.
	delRec := env.doReq(http.MethodDelete, "/api/v1/auth/passkeys/"+itoa64(created.ID), nil, newSess)
	require.Equal(t, http.StatusOK, delRec.Code)

	// Verify audit trail covers register, login, clone warning, step-up, PAT denial, and delete.
	logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Limit: 100})
	require.NoError(t, err)
	actions := make(map[string]bool)
	for _, l := range logs {
		actions[l.Action] = true
	}
	assert.True(t, actions["auth.passkey.registered"])
	assert.True(t, actions["auth.login.success"])
	assert.True(t, actions["auth.passkey.clone_detected"])
	assert.True(t, actions["auth.step_up.verified"])
	assert.True(t, actions["auth.api_token.denied"])
	assert.True(t, actions["auth.passkey.deleted"])
}

func TestPasskeysRateLimitAndStepUpBackoff(t *testing.T) {
	t.Parallel()
	env := newPasskeyTestEnv(t)
	pwd := "StrongPass#123456"
	_, ownerSess := createAdminSessionWithRole(t, env, "pk-rl-owner", pwd, auth.RoleOwner)

	// Step up and register a passkey.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": pwd}, ownerSess).Code)
	regBeginRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, ownerSess)
	require.Equal(t, http.StatusOK, regBeginRec.Code)
	var regBegin struct {
		ChallengeToken string `json:"challenge_token"`
		Options        struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
				User      struct {
					ID string `json:"id"`
				} `json:"user"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	require.NoError(t, json.Unmarshal(regBeginRec.Body.Bytes(), &regBegin))
	userHandle, err := base64.RawURLEncoding.DecodeString(regBegin.Options.PublicKey.User.ID)
	require.NoError(t, err)
	authDev := newSoftAuthenticator(t)
	cred := authDev.makeCredential(t, regBegin.Options.PublicKey.Challenge, testPasskeyOrigin, userHandle)
	require.Equal(t, http.StatusCreated, env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/finish", map[string]any{
		"challenge_token": regBegin.ChallengeToken,
		"label":           "Backoff Key",
		"credential":      cred,
	}, ownerSess).Code)

	// Repeated failed passkey step-ups trigger session revocation and/or backoff.
	var sawRevokedOrBackoff bool
	for attempt := 0; attempt < 6; attempt++ {
		suBeginRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/begin", map[string]any{}, ownerSess)
		if suBeginRec.Code == http.StatusTooManyRequests || suBeginRec.Code == http.StatusUnauthorized {
			sawRevokedOrBackoff = true
			break
		}
		require.Equal(t, http.StatusOK, suBeginRec.Code)
		var suBegin struct {
			ChallengeToken string `json:"challenge_token"`
			Options        struct {
				PublicKey struct {
					Challenge string `json:"challenge"`
				} `json:"publicKey"`
			} `json:"options"`
		}
		require.NoError(t, json.Unmarshal(suBeginRec.Body.Bytes(), &suBegin))
		badAssertion := authDev.makeAssertion(t, suBegin.Options.PublicKey.Challenge, "https://phishing.example.com", uint32(attempt+1))
		rec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/finish", map[string]any{
			"challenge_token": suBegin.ChallengeToken,
			"credential":      badAssertion,
		}, ownerSess)
		if rec.Code == http.StatusTooManyRequests || rec.Code == http.StatusUnauthorized {
			sawRevokedOrBackoff = true
			break
		}
		require.Equal(t, http.StatusBadRequest, rec.Code)
	}
	assert.True(t, sawRevokedOrBackoff, "repeated failed passkey step-ups must revoke session or trigger 429 backoff")

	// Login begin enforces IP rate limiter (newPasskeyTestEnv sets 100 req/min).
	var saw429 bool
	for i := 0; i < 105; i++ {
		rec := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/begin", map[string]any{})
		if rec.Code == http.StatusTooManyRequests {
			saw429 = true
			assert.NotEmpty(t, rec.Header().Get("Retry-After"))
			break
		}
		require.Equal(t, http.StatusOK, rec.Code)
	}
	assert.True(t, saw429, "passkey login/begin must enforce IP rate limit")
}

func TestPasskeysHTTPBoundaries(t *testing.T) {
	t.Parallel()
	env := newPasskeyTestEnv(t)
	pwd := "StrongPass#123456"
	owner, ownerSess := createAdminSessionWithRole(t, env, "pk-bound-owner", pwd, auth.RoleOwner)

	// Unauthenticated requests to protected passkey endpoints return 401.
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/auth/passkeys"},
		{http.MethodDelete, "/api/v1/auth/passkeys/1"},
		{http.MethodPost, "/api/v1/auth/passkeys/register/begin"},
		{http.MethodPost, "/api/v1/auth/passkeys/register/finish"},
		{http.MethodPost, "/api/v1/auth/passkeys/step-up/begin"},
		{http.MethodPost, "/api/v1/auth/passkeys/step-up/finish"},
	} {
		rec := env.doReq(tc.method, tc.path, map[string]any{}, nil)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "expected 401 on %s %s", tc.method, tc.path)
	}

	// Cross-origin Origin or Sec-Fetch-Site on public login endpoints returns 403 csrf_failed.
	for _, path := range []string{"/api/v1/auth/passkeys/login/begin", "/api/v1/auth/passkeys/login/finish"} {
		for _, hdr := range []struct {
			name  string
			value string
		}{
			{"Origin", "https://evil.example.com"},
			{"Sec-Fetch-Site", "cross-site"},
		} {
			req := httptest.NewRequest(http.MethodPost, testPasskeyOrigin+path, bytes.NewReader([]byte(`{}`)))
			req.RemoteAddr = "198.51.100.43:54321"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(hdr.name, hdr.value)
			rec := httptest.NewRecorder()
			env.srv.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusForbidden, rec.Code, "expected 403 for %s: %s on %s", hdr.name, hdr.value, path)
			assert.Contains(t, rec.Body.String(), "csrf_failed")
		}
	}

	// Non-JSON Content-Type on */finish endpoints returns 415 unsupported_media_type.
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": pwd}, ownerSess).Code)
	for _, tc := range []struct {
		path string
		sess *clientSession
	}{
		{"/api/v1/auth/passkeys/login/finish", nil},
		{"/api/v1/auth/passkeys/register/finish", ownerSess},
		{"/api/v1/auth/passkeys/step-up/finish", ownerSess},
	} {
		req := httptest.NewRequest(http.MethodPost, testPasskeyOrigin+tc.path, bytes.NewReader([]byte(`{}`)))
		req.RemoteAddr = "198.51.100.44:54321"
		req.Header.Set("Content-Type", "text/plain")
		req.Header.Set("Origin", testPasskeyOrigin)
		if tc.sess != nil {
			for _, c := range tc.sess.cookies {
				req.AddCookie(c)
			}
			req.Header.Set("X-Waygate-CSRF", tc.sess.csrf)
		}
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code, "expected 415 on %s", tc.path)
	}

	// Reaching MaxPasskeysPerAdmin returns 409 passkey_limit_reached on both begin and finish.
	seedCred := func(idx int) {
		credID := make([]byte, 32)
		_, err := rand.Read(credID)
		require.NoError(t, err)
		err = env.st.CreateWebAuthnCredentialWithLimit(context.Background(), &store.WebAuthnCredential{
			AdminID:         owner.ID,
			CredentialID:    credID,
			PublicKey:       []byte{0x01, 0x02, 0x03},
			AttestationType: "none",
			Transports:      []string{"internal"},
			Label:           "Key " + itoa64(int64(idx+1)),
		}, auth.MaxPasskeysPerAdmin)
		require.NoError(t, err)
	}
	for i := 0; i < auth.MaxPasskeysPerAdmin-1; i++ {
		seedCred(i)
	}
	regBeginRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, ownerSess)
	require.Equal(t, http.StatusOK, regBeginRec.Code)
	var regBegin struct {
		ChallengeToken string `json:"challenge_token"`
		Options        struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
				User      struct {
					ID string `json:"id"`
				} `json:"user"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	require.NoError(t, json.Unmarshal(regBeginRec.Body.Bytes(), &regBegin))
	// Race the final slot before finish to verify transactional cap on finish as well.
	seedCred(auth.MaxPasskeysPerAdmin - 1)
	beginBlocked := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, ownerSess)
	assert.Equal(t, http.StatusConflict, beginBlocked.Code)
	assert.Contains(t, beginBlocked.Body.String(), "passkey_limit_reached")

	userHandle, err := base64.RawURLEncoding.DecodeString(regBegin.Options.PublicKey.User.ID)
	require.NoError(t, err)
	extraDev := newSoftAuthenticator(t)
	extraCred := extraDev.makeCredential(t, regBegin.Options.PublicKey.Challenge, testPasskeyOrigin, userHandle)
	limitRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/finish", map[string]any{
		"challenge_token": regBegin.ChallengeToken,
		"label":           "One Too Many",
		"credential":      extraCred,
	}, ownerSess)
	assert.Equal(t, http.StatusConflict, limitRec.Code)
	assert.Contains(t, limitRec.Body.String(), "passkey_limit_reached")
}

func registerTestPasskey(t *testing.T, env *testEnv, sess *clientSession, pwd, label string) *softAuthenticator {
	t.Helper()
	require.Equal(t, http.StatusOK, env.doReq(http.MethodPost, "/api/v1/auth/step-up", map[string]any{"password": pwd}, sess).Code)
	regBeginRec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/begin", map[string]any{}, sess)
	require.Equal(t, http.StatusOK, regBeginRec.Code)
	var regBegin struct {
		ChallengeToken string `json:"challenge_token"`
		Options        struct {
			PublicKey struct {
				Challenge string `json:"challenge"`
				User      struct {
					ID string `json:"id"`
				} `json:"user"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	require.NoError(t, json.Unmarshal(regBeginRec.Body.Bytes(), &regBegin))
	userHandle, err := base64.RawURLEncoding.DecodeString(regBegin.Options.PublicKey.User.ID)
	require.NoError(t, err)
	authDev := newSoftAuthenticator(t)
	cred := authDev.makeCredential(t, regBegin.Options.PublicKey.Challenge, testPasskeyOrigin, userHandle)
	require.Equal(t, http.StatusCreated, env.doReq(http.MethodPost, "/api/v1/auth/passkeys/register/finish", map[string]any{
		"challenge_token": regBegin.ChallengeToken,
		"label":           label,
		"credential":      cred,
	}, sess).Code)
	return authDev
}

func TestPasskeysLoginCloneAndPostResolutionBackoff(t *testing.T) {
	t.Parallel()
	env := newPasskeyTestEnv(t, func(cfg *Config) {
		cfg.LoginBackoff = auth.NewAccountBackoff(auth.AccountBackoffConfig{
			Threshold: 2,
			BaseDelay: 10 * time.Second,
			Now:       cfg.Now,
		})
	})
	pwd := "StrongPass#123456"
	owner, ownerSess := createAdminSessionWithRole(t, env, "pk-login-bo", pwd, auth.RoleOwner)
	authDev := registerTestPasskey(t, env, ownerSess, pwd, "Backoff Login Key")

	beginLogin := func() (string, string) {
		rec := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/begin", map[string]any{})
		require.Equal(t, http.StatusOK, rec.Code)
		var out struct {
			ChallengeToken string `json:"challenge_token"`
			Options        struct {
				PublicKey struct {
					Challenge string `json:"challenge"`
				} `json:"publicKey"`
			} `json:"options"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out.ChallengeToken, out.Options.PublicKey.Challenge
	}

	// Establish stored sign_count = 5 via valid passkey login.
	tok, chal := beginLogin()
	okRec := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_token": tok,
		"credential":      authDev.makeAssertion(t, chal, testPasskeyOrigin, 5),
	})
	require.Equal(t, http.StatusOK, okRec.Code)

	// Failure 1: clone-detected sign_count regression records auth.login.failed + login backoff.
	tok, chal = beginLogin()
	cloneRec := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_token": tok,
		"credential":      authDev.makeAssertion(t, chal, testPasskeyOrigin, 3),
	})
	require.Equal(t, http.StatusUnauthorized, cloneRec.Code)
	assert.Contains(t, cloneRec.Body.String(), "passkey_clone_detected")

	// Failure 2: post-resolution wrong-origin assertion reaches login backoff threshold=2.
	tok, chal = beginLogin()
	badOriginRec := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_token": tok,
		"credential":      authDev.makeAssertion(t, chal, "https://phishing.example.com", 6),
	})
	require.Equal(t, http.StatusUnauthorized, badOriginRec.Code)
	assert.Contains(t, badOriginRec.Body.String(), "passkey_failed")

	// Password login from the same IP is now blocked by loginBackoff (429).
	pwBody, _ := json.Marshal(map[string]string{"username": owner.Username, "password": pwd})
	pwReq := httptest.NewRequest(http.MethodPost, testPasskeyOrigin+"/api/v1/auth/login", bytes.NewReader(pwBody))
	pwReq.RemoteAddr = "198.51.100.42:54321"
	pwReq.Header.Set("Content-Type", "application/json")
	pwReq.Header.Set("Origin", testPasskeyOrigin)
	pwRec := httptest.NewRecorder()
	env.srv.ServeHTTP(pwRec, pwReq)
	require.Equal(t, http.StatusTooManyRequests, pwRec.Code)
	assert.NotEmpty(t, pwRec.Header().Get("Retry-After"))

	// A valid discoverable passkey login remains usable despite the password-login backoff.
	tok, chal = beginLogin()
	validAfterLockout := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/finish", map[string]any{
		"challenge_token": tok,
		"credential":      authDev.makeAssertion(t, chal, testPasskeyOrigin, 7),
	})
	require.Equal(t, http.StatusOK, validAfterLockout.Code)

	logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Limit: 100})
	require.NoError(t, err)
	var sawCloneLoginFailed, sawVerifyLoginFailed bool
	for _, l := range logs {
		if l.Action == "auth.login.failed" && l.Actor == owner.Username {
			if strings.Contains(l.MetaJSON, `"reason":"passkey_clone_detected"`) {
				sawCloneLoginFailed = true
			}
			if strings.Contains(l.MetaJSON, `"reason":"passkey_verification_failed"`) {
				sawVerifyLoginFailed = true
			}
		}
	}
	assert.True(t, sawCloneLoginFailed, "clone-detected passkey login must emit auth.login.failed with passkey_clone_detected")
	assert.True(t, sawVerifyLoginFailed, "post-resolution verification failure must emit auth.login.failed for the resolved admin")
}

func TestPasskeysStepUpChallengeAndMalformedBackoff(t *testing.T) {
	t.Parallel()
	env := newPasskeyTestEnv(t)
	pwd := "StrongPass#123456"

	// Part 1: repeated invalid/replayed step-up challenges trigger stepUpBackoff (429).
	chalOwner, chalSess := createAdminSessionWithRole(t, env, "pk-su-chal", pwd, auth.RoleOwner)
	chalDev := registerTestPasskey(t, env, chalSess, pwd, "Challenge Backoff Key")
	var sawChal429 bool
	for attempt := 0; attempt < 4; attempt++ {
		rec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/finish", map[string]any{
			"challenge_token": "invalid-or-replayed-token",
			"credential":      chalDev.makeAssertion(t, "dGVzdC1jaGFsbGVuZ2U", testPasskeyOrigin, uint32(attempt+1)),
		}, chalSess)
		if rec.Code == http.StatusTooManyRequests {
			sawChal429 = true
			assert.NotEmpty(t, rec.Header().Get("Retry-After"))
			break
		}
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "invalid_challenge")
	}
	assert.True(t, sawChal429, "repeated invalid/replayed passkey step-up challenges must trigger 429 backoff")

	logs, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Limit: 100})
	require.NoError(t, err)
	var sawInvalidChallenge bool
	for _, l := range logs {
		if l.Action == "auth.step_up.failed" && l.Actor == chalOwner.Username && strings.Contains(l.MetaJSON, `"reason":"invalid_challenge"`) {
			sawInvalidChallenge = true
		}
	}
	assert.True(t, sawInvalidChallenge)

	// Part 2: repeated malformed assertion payloads route through handlePasskeyStepUpFailure (429 backoff + audit).
	malOwner, malSess := createAdminSessionWithRole(t, env, "pk-su-mal", pwd, auth.RoleOwner)
	_ = registerTestPasskey(t, env, malSess, pwd, "Malformed Backoff Key")
	var sawMalformed429 bool
	for attempt := 0; attempt < 4; attempt++ {
		rec := env.doReq(http.MethodPost, "/api/v1/auth/passkeys/step-up/finish", map[string]any{
			"challenge_token": "any-token",
			"credential":      map[string]any{"type": "public-key", "response": "not-an-object"},
		}, malSess)
		if rec.Code == http.StatusTooManyRequests {
			sawMalformed429 = true
			assert.NotEmpty(t, rec.Header().Get("Retry-After"))
			break
		}
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "passkey_failed")
	}
	assert.True(t, sawMalformed429, "repeated malformed passkey step-up assertions must trigger 429 backoff")

	logs, err = env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Limit: 100})
	require.NoError(t, err)
	var sawMalformedAudit bool
	for _, l := range logs {
		if l.Action == "auth.step_up.failed" && l.Actor == malOwner.Username && strings.Contains(l.MetaJSON, `"reason":"malformed_assertion"`) {
			sawMalformedAudit = true
		}
	}
	assert.True(t, sawMalformedAudit)
}

func TestPasskeyChallengeCapReturns429(t *testing.T) {
	t.Parallel()

	env := newPasskeyTestEnv(t)
	ctx := context.Background()
	exp := env.now.UTC().Add(5 * time.Minute)
	for i := range store.MaxActiveWebAuthnLoginChallenges {
		require.NoError(t, env.st.CreateWebAuthnChallenge(ctx, &store.WebAuthnChallenge{
			ChallengeHash:   "cap-test-hash-" + itoa64(int64(i)),
			Purpose:         store.WebAuthnPurposeLogin,
			SessionDataJSON: "{}",
			ExpiresAt:       exp,
			CreatedAt:       env.now.UTC(),
		}, env.now.UTC()))
	}

	rec := doPasskeyPublicReq(env, "/api/v1/auth/passkeys/login/begin", map[string]any{})
	require.Equal(t, http.StatusTooManyRequests, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "too_many_challenges")
}
