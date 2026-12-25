package sync

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/metrics"
	"github.com/prorok210/waygate/internal/proto"
)

func TestExtractUserOnlineIPsNormalizesChainEmailsAndFiltersInvalid(t *testing.T) {
	t.Parallel()
	got := extractUserOnlineIPs([]proto.UserOnlineIP{
		{Email: "egress-exit1", IP: "198.51.100.1", LastSeen: 1000},
		{Email: "transit-v4", IP: "198.51.100.2", LastSeen: 1000},
		{Email: "alice/iphone#c10", IP: "198.51.100.72", LastSeen: 1000},
		{Email: "alice/iphone#c12", IP: "203.0.113.88", LastSeen: 1050},
		{Email: "bob/laptop", IP: "::ffff:192.0.2.15", LastSeen: 0},
		{Email: "carol/home", IP: "2001:db8::99", LastSeen: 900},
		{Email: "bad/loopback", IP: "127.0.0.1", LastSeen: 2000},
		{Email: "bad/unspec", IP: "0.0.0.0", LastSeen: 2000},
		{Email: "bad/garbage", IP: "not-an-ip", LastSeen: 2000},
	}, 1200)

	require.Len(t, got, 4)
	assert.Equal(t, metrics.UserOnlineIP{
		Username: "alice/iphone",
		IP:       "203.0.113.88",
		LastSeen: 1050,
	}, got[0])
	assert.Equal(t, metrics.UserOnlineIP{
		Username: "alice/iphone",
		IP:       "198.51.100.72",
		LastSeen: 1000,
	}, got[1])
	assert.Equal(t, metrics.UserOnlineIP{
		Username: "bob/laptop",
		IP:       "192.0.2.15",
		LastSeen: 1200,
	}, got[2])
	assert.Equal(t, metrics.UserOnlineIP{
		Username: "carol/home",
		IP:       "2001:db8::99",
		LastSeen: 900,
	}, got[3])

	assert.Nil(t, extractUserOnlineIPs(nil, 1200))
}
