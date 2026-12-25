package store

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/crypto"
)

func TestNodeTLSCertsCRUDConstraintsAndEncryption(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := openTestStore(t)

	node1 := createTestReverseNode(t, s, "tls-node-1")
	node2 := createTestReverseNode(t, s, "tls-node-2")

	key := bytes.Repeat([]byte{0x42}, crypto.KeySize)
	box, err := crypto.NewBox(key)
	require.NoError(t, err)

	plainKey := []byte("-----BEGIN PRIVATE KEY-----\nMOCK-KEY\n-----END PRIVATE KEY-----\n")
	sealedKey, err := EncryptNodeTLSKey(box, plainKey)
	require.NoError(t, err)
	assert.NotEqual(t, plainKey, sealedKey)

	decKey, err := DecryptNodeTLSKey(box, sealedKey)
	require.NoError(t, err)
	assert.Equal(t, plainKey, decKey)

	wrongBox, err := crypto.NewBox(bytes.Repeat([]byte{0x24}, crypto.KeySize))
	require.NoError(t, err)
	_, err = DecryptNodeTLSKey(wrongBox, sealedKey)
	require.Error(t, err)

	now := time.Now().UTC().Truncate(time.Second)
	notAfter := now.Add(89 * 24 * time.Hour)
	created, err := s.CreateNodeTLSCert(ctx, &NodeTLSCert{
		NodeID:            node1.ID,
		Domain:            "Edge1.Example.COM",
		ChallengeType:     NodeTLSChallengeDNS01,
		Status:            NodeTLSCertStatusValid,
		CertPEM:           "-----BEGIN CERTIFICATE-----\nMOCK\n-----END CERTIFICATE-----\n",
		KeyPEMEnc:         sealedKey,
		NotBefore:         &now,
		NotAfter:          &notAfter,
		Issuer:            "Let's Encrypt",
		FingerprintSHA256: "ABCDEF0123456789",
		LastRenewedAt:     &now,
	})
	require.NoError(t, err)
	assert.Equal(t, "edge1.example.com", created.Domain)
	assert.Equal(t, "abcdef0123456789", created.FingerprintSHA256)
	assert.Equal(t, NodeTLSCertStatusValid, created.Status)

	// Duplicate (node_id, domain) fails with ErrConflict.
	_, err = s.CreateNodeTLSCert(ctx, &NodeTLSCert{
		NodeID:        node1.ID,
		Domain:        "edge1.example.com",
		ChallengeType: NodeTLSChallengeTLSALPN01,
	})
	require.ErrorIs(t, err, ErrConflict)

	// Same domain on another node succeeds.
	otherNodeCert, err := s.CreateNodeTLSCert(ctx, &NodeTLSCert{
		NodeID:        node2.ID,
		Domain:        "edge1.example.com",
		ChallengeType: NodeTLSChallengeTLSALPN01,
		Status:        NodeTLSCertStatusPending,
	})
	require.NoError(t, err)
	assert.Equal(t, node2.ID, otherNodeCert.NodeID)

	// Upsert preserves existing cert_pem while updating challenge_type.
	upserted, err := s.UpsertNodeTLSCert(ctx, &NodeTLSCert{
		NodeID:        node1.ID,
		Domain:        "edge1.example.com",
		ChallengeType: NodeTLSChallengeTLSALPN01,
		Status:        NodeTLSCertStatusPending,
	})
	require.NoError(t, err)
	assert.Equal(t, created.ID, upserted.ID)
	assert.Equal(t, NodeTLSChallengeTLSALPN01, upserted.ChallengeType)
	assert.Equal(t, NodeTLSCertStatusValid, upserted.Status)
	assert.Equal(t, created.CertPEM, upserted.CertPEM)

	gotByDomain, err := s.GetNodeTLSCertByDomain(ctx, node1.ID, "EDGE1.example.com")
	require.NoError(t, err)
	assert.Equal(t, created.ID, gotByDomain.ID)

	require.NoError(t, s.UpdateNodeTLSCertStatus(ctx, created.ID, NodeTLSCertStatusExpiring, "renewal approaching"))
	got, err := s.GetNodeTLSCert(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, NodeTLSCertStatusExpiring, got.Status)
	assert.Equal(t, "renewal approaching", got.LastError)

	// Add second domain on node1 and prune first.
	_, err = s.CreateNodeTLSCert(ctx, &NodeTLSCert{
		NodeID:        node1.ID,
		Domain:        "edge2.example.com",
		ChallengeType: NodeTLSChallengeDNS01,
		Status:        NodeTLSCertStatusPending,
	})
	require.NoError(t, err)

	pruned, err := s.PruneNodeTLSCertsExceptDomains(ctx, node1.ID, []string{"edge2.example.com"})
	require.NoError(t, err)
	assert.Equal(t, int64(1), pruned)

	node1List, err := s.ListNodeTLSCerts(ctx, node1.ID)
	require.NoError(t, err)
	require.Len(t, node1List, 1)
	assert.Equal(t, "edge2.example.com", node1List[0].Domain)

	// Cascade delete on node deletion removes node2 certs.
	require.NoError(t, s.DeleteNode(ctx, node2.ID))
	_, err = s.GetNodeTLSCert(ctx, otherNodeCert.ID)
	require.ErrorIs(t, err, ErrNotFound)
}
