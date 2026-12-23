package topology

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseNodeCoreHintsAndCompileFailClosedWithoutResolver(t *testing.T) {
	t.Parallel()

	t.Run("CoreTypeNone succeeds with nil resolver", func(t *testing.T) {
		hints, err := ParseNodeCoreHintsWithResolver(NodeConfig{
			ID:       1,
			Name:     "none-node",
			CoreType: CoreTypeNone,
			Enabled:  true,
		}, nil)
		require.NoError(t, err)
		assert.Equal(t, CoreTypeNone, hints.CoreType)

		compiled, err := CompileClusterWithOptions(ClusterState{
			Nodes: []NodeConfig{{
				ID:       1,
				Name:     "none-node",
				CoreType: CoreTypeNone,
				Enabled:  true,
			}},
		}, CompileOptions{})
		require.NoError(t, err)
		assert.Contains(t, compiled.NodesByID, int64(1))
	})

	for _, coreType := range []string{CoreTypeSingbox, CoreTypeXray, CoreTypeHAProxy, ""} {
		t.Run("nil resolver fails closed for core_type="+coreType, func(t *testing.T) {
			node := NodeConfig{
				ID:             1,
				Name:           "node-" + coreType,
				CoreType:       coreType,
				Enabled:        true,
				CoreConfigJSON: `{}`,
			}
			_, err := ParseNodeCoreHintsWithResolver(node, nil)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "no core node parser registered")

			_, err = CompileClusterWithOptions(ClusterState{
				Nodes: []NodeConfig{node},
			}, CompileOptions{})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "no core node parser registered")
		})

		t.Run("unmatched resolver fails closed for core_type="+coreType, func(t *testing.T) {
			node := NodeConfig{
				ID:             1,
				Name:           "node-unmatched-" + coreType,
				CoreType:       coreType,
				Enabled:        true,
				CoreConfigJSON: `{}`,
			}
			emptyResolver := func(string) (CoreNodeParser, bool) { return nil, false }
			_, err := ParseNodeCoreHintsWithResolver(node, emptyResolver)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "no core node parser registered")

			_, err = CompileClusterWithOptions(ClusterState{
				Nodes: []NodeConfig{node},
			}, CompileOptions{ResolveNodeParser: emptyResolver})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "no core node parser registered")
		})
	}
}
