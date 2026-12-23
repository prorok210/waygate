package haproxy

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/prorok210/waygate/internal/core"
)

func TestValidateRawHAProxyTextPrechecksDoubleQuotedEnvExpansion(t *testing.T) {
	t.Parallel()

	validCases := []struct {
		name string
		text string
	}{
		{
			name: "plain_config",
			text: "global\n    maxconn 2048\ndefaults\n    mode tcp\nfrontend ft_443\n    bind 0.0.0.0:443\n    default_backend bk_1\nbackend bk_1\n    server s1 198.51.100.20:443\n",
		},
		{
			name: "unquoted_dollar_literal",
			text: "frontend ft_443\n    bind 0.0.0.0:443\n    acl lit req.len -m str $LITERAL\n",
		},
		{
			name: "single_quoted_dollar_literal",
			text: "frontend ft_443\n    bind 0.0.0.0:443\n    acl lit req.len -m str '$SECRET'\n",
		},
		{
			name: "double_quoted_without_dollar",
			text: "frontend ft_443\n    bind 0.0.0.0:443\n    acl lit req.len -m str \"plain-value\"\n",
		},
		{
			name: "comment_with_double_quoted_dollar_ignored",
			text: "# note: don't use \"$SECRET\"\nfrontend ft_443\n    bind 0.0.0.0:443\n",
		},
	}

	for _, tc := range validCases {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			require.NoError(t, validateRawHAProxyTextPrechecks(tc.text))
		})
	}

	rejectedCases := []struct {
		name string
		text string
	}{
		{
			name: "double_quoted_secret",
			text: "frontend ft_443\n    bind 0.0.0.0:443 name \"$SECRET\"\n",
		},
		{
			name: "double_quoted_prefixed_var",
			text: "backend bk_1\n    server s1 \"host-$PORT\"\n",
		},
		{
			name: "double_quoted_positional_or_double_dollar",
			text: "frontend ft_443\n    acl bad \"$$\"\n",
		},
		{
			name: "double_quoted_after_single_quoted_token",
			text: "frontend ft_443\n    acl bad '$OK' \"$SECRET\"\n",
		},
		{
			name: "double_quoted_after_inline_hash",
			text: "frontend ft_443\n    acl bad foo#\"$SECRET\"\n",
		},
		{
			name: "double_quoted_after_unmatched_single_quote",
			text: "frontend ft_443\n    acl bad foo'bar \"$SECRET\"\n",
		},
	}

	for _, tc := range rejectedCases {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			err := validateRawHAProxyTextPrechecks(tc.text)
			require.ErrorIs(t, err, core.ErrInvalidRawConfig)
			assert.Contains(t, err.Error(), "double quotes")
		})
	}

	// End-to-end validateRawHAProxyConfig also rejects double-quoted $SECRET.
	err := validateRawHAProxyConfig([]byte("frontend ft_443\n    bind 0.0.0.0:443\n    acl bad \"$SECRET\"\n"))
	require.ErrorIs(t, err, core.ErrInvalidRawConfig)
}
