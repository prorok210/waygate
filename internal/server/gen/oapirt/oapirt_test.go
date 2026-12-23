package oapirt

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBindQueryParameterWithOptions(t *testing.T) {
	t.Run("rejects duplicate scalar query parameters", func(t *testing.T) {
		var q *string
		err := BindQueryParameterWithOptions("form", true, false, "q", url.Values{"q": {"a", "b"}}, &q, BindQueryParameterOptions{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate query parameter")

		var emptyFirst *string
		err = BindQueryParameterWithOptions("form", true, false, "q", url.Values{"q": {"", "b"}}, &emptyFirst, BindQueryParameterOptions{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate query parameter")
	})

	t.Run("handles missing and empty parameters according to required flag", func(t *testing.T) {
		var opt *string
		require.NoError(t, BindQueryParameterWithOptions("form", true, false, "q", url.Values{}, &opt, BindQueryParameterOptions{}))
		assert.Nil(t, opt)

		require.NoError(t, BindQueryParameterWithOptions("form", true, false, "q", url.Values{"q": {"   "}}, &opt, BindQueryParameterOptions{}))
		assert.Nil(t, opt)

		var reqErr *RequiredParameterError
		err := BindQueryParameterWithOptions("form", true, true, "q", url.Values{}, &opt, BindQueryParameterOptions{})
		require.ErrorAs(t, err, &reqErr)
		assert.Equal(t, "q", reqErr.ParamName)

		err = BindQueryParameterWithOptions("form", true, true, "q", url.Values{"q": {"   "}}, &opt, BindQueryParameterOptions{})
		require.ErrorAs(t, err, &reqErr)
		assert.Equal(t, "q", reqErr.ParamName)
	})

	t.Run("binds single scalar values", func(t *testing.T) {
		var s *string
		require.NoError(t, BindQueryParameterWithOptions("form", true, false, "q", url.Values{"q": {"eu"}}, &s, BindQueryParameterOptions{}))
		require.NotNil(t, s)
		assert.Equal(t, "eu", *s)

		var n *int
		require.NoError(t, BindQueryParameterWithOptions("form", true, false, "limit", url.Values{"limit": {"10"}}, &n, BindQueryParameterOptions{}))
		require.NotNil(t, n)
		assert.Equal(t, 10, *n)
	})
}
