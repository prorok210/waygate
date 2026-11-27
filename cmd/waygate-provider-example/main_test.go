package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExampleProviderVMAndDNSFlows(t *testing.T) {
	t.Run("vm manifest and lifecycle", func(t *testing.T) {
		var out bytes.Buffer
		code := run(strings.NewReader(`{"protocol_version":1,"action":"manifest"}`), &out, false)
		require.Equal(t, 0, code)
		var mResp struct {
			OK     bool           `json:"ok"`
			Result manifestResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &mResp))
		assert.True(t, mResp.OK)
		assert.Equal(t, "example-vm", mResp.Result.Kind)
		assert.Equal(t, "vm", mResp.Result.Category)
		assert.True(t, mResp.Result.Capabilities.CanAllocateIP)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"allocate_ip","config":{"api_token":"tok"},"payload":{"family":"ipv4","server_id":"srv-1"}}`), &out, false)
		require.Equal(t, 0, code)
		var allocResp struct {
			OK     bool        `json:"ok"`
			Result allocatedIP `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &allocResp))
		assert.True(t, allocResp.OK)
		assert.Equal(t, exampleIPv4, allocResp.Result.IP)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"assign_ip","config":{"api_token":"tok"},"payload":{"ip_id":"ex-ipv4-200","server_id":"srv-1"}}`), &out, false)
		assert.Equal(t, 0, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"release_ip","config":{"api_token":"tok"},"payload":{"ip_id":"ex-ipv4-200"}}`), &out, false)
		assert.Equal(t, 0, code)
	})

	t.Run("dns manifest and update_records", func(t *testing.T) {
		var out bytes.Buffer
		code := run(strings.NewReader(`{"protocol_version":1,"action":"manifest"}`), &out, true)
		require.Equal(t, 0, code)
		var mResp struct {
			OK     bool           `json:"ok"`
			Result manifestResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &mResp))
		assert.True(t, mResp.OK)
		assert.Equal(t, "example-dns", mResp.Result.Kind)
		assert.Equal(t, "dns", mResp.Result.Category)
		assert.True(t, mResp.Result.Capabilities.CanManageDNS)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"update_records","config":{"api_token":"tok","zone_id":"zone-1"},"payload":{"records":[{"type":"A","name":"edge.example.com","content":"203.0.113.200"}]}}`), &out, true)
		require.Equal(t, 0, code)
		var dnsResp struct {
			OK     bool `json:"ok"`
			Result struct {
				Changes []dnsRecordChange `json:"changes"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &dnsResp))
		assert.True(t, dnsResp.OK)
		require.Len(t, dnsResp.Result.Changes, 1)
		assert.Equal(t, "203.0.113.200", dnsResp.Result.Changes[0].NewContent)
		assert.Equal(t, prevExampleIPv4, dnsResp.Result.Changes[0].PreviousContent)
	})

	t.Run("invalid protocol and config fail closed", func(t *testing.T) {
		var out bytes.Buffer
		code := run(strings.NewReader(`{"protocol_version":99,"action":"manifest"}`), &out, false)
		assert.Equal(t, 1, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"validate","config":{"api_token":"invalid-token"}}`), &out, false)
		assert.Equal(t, 1, code)
	})
}
