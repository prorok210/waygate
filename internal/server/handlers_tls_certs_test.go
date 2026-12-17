package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/store"
	clustersync "github.com/prorok210/waygate/internal/sync"
)

func TestNodeTLSCertsHandlersAuthAuditAndErrors(t *testing.T) {
	tlsSvc := NewMockNodeTLSCertService(t)
	env := newTestEnv(t, func(cfg *Config) {
		cfg.TLSCerts = tlsSvc
	})
	sess := env.fastLogin(t)

	node := &store.Node{
		Name:           "tls-api-node",
		ConnectionMode: store.NodeConnectionModeDirect,
		AgentAddr:      "192.0.2.30:9223",
		PublicIPv4:     "192.0.2.30",
		PublicDomain:   "edge.example.com",
		CoreType:       "xray",
		DirectPort:     8443,
		TransitPort:    8444,
		Enabled:        true,
	}
	require.NoError(t, env.st.CreateNode(context.Background(), node))
	nidStr := strconv.FormatInt(node.ID, 10)

	// Unauthenticated request returns 401.
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/nodes/"+nidStr+"/tls-certs", nil)
	recUnauth := httptest.NewRecorder()
	env.srv.ServeHTTP(recUnauth, reqUnauth)
	assert.Equal(t, http.StatusUnauthorized, recUnauth.Code)

	// List node TLS certs never exposes KeyPEMEnc.
	now := time.Now().UTC().Truncate(time.Second)
	exp := now.Add(60 * 24 * time.Hour)
	cert := store.NodeTLSCert{
		ID:                7,
		NodeID:            node.ID,
		Domain:            "edge.example.com",
		ChallengeType:     store.NodeTLSChallengeDNS01,
		Status:            store.NodeTLSCertStatusValid,
		CertPEM:           "CERT-PEM",
		KeyPEMEnc:         []byte("SECRET-ENCRYPTED-KEY"),
		NotBefore:         &now,
		NotAfter:          &exp,
		Issuer:            "Let's Encrypt",
		FingerprintSHA256: "deadbeef",
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	tlsSvc.EXPECT().ListNodeCerts(mock.Anything, node.ID).Return([]store.NodeTLSCert{cert}, nil).Once()

	recList := env.doReq(http.MethodGet, "/api/v1/nodes/"+nidStr+"/tls-certs", nil, sess)
	require.Equal(t, http.StatusOK, recList.Code)
	assert.NotContains(t, recList.Body.String(), "key_pem")
	assert.NotContains(t, recList.Body.String(), "SECRET-ENCRYPTED-KEY")

	var listResp ListNodeTLSCertsResponse
	require.NoError(t, json.Unmarshal(recList.Body.Bytes(), &listResp))
	require.Len(t, listResp.Items, 1)
	assert.Equal(t, "edge.example.com", listResp.Items[0].Domain)
	assert.True(t, listResp.Items[0].HasCert)

	// POST renew without CSRF fails 403.
	reqNoCSRF := httptest.NewRequest(http.MethodPost, "/api/v1/nodes/"+nidStr+"/tls-certs/7/renew", nil)
	for _, c := range sess.cookies {
		reqNoCSRF.AddCookie(c)
	}
	recNoCSRF := httptest.NewRecorder()
	env.srv.ServeHTTP(recNoCSRF, reqNoCSRF)
	assert.Equal(t, http.StatusForbidden, recNoCSRF.Code)

	// Valid POST renew succeeds and writes audit event.
	tlsSvc.EXPECT().RenewNodeCert(mock.Anything, node.ID, int64(7)).Return(&cert, nil).Once()
	recRenew := env.doReq(http.MethodPost, "/api/v1/nodes/"+nidStr+"/tls-certs/7/renew", nil, sess)
	require.Equal(t, http.StatusOK, recRenew.Code)

	auditRows, err := env.st.ListAuditLogs(context.Background(), store.AuditLogFilter{Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, auditRows)
	assert.Equal(t, "node.tls_cert.renew", auditRows[0].Action)

	// Invalid precondition error returns 400.
	tlsSvc.EXPECT().RenewNodeCert(mock.Anything, node.ID, int64(7)).Return(nil, clustersync.ErrNodeTLSCertInvalid).Once()
	recBad := env.doReq(http.MethodPost, "/api/v1/nodes/"+nidStr+"/tls-certs/7/renew", nil, sess)
	assert.Equal(t, http.StatusBadRequest, recBad.Code)
}
