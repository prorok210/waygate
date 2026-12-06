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
		assert.True(t, mResp.Result.Capabilities.CanRotateIP)
		assert.True(t, mResp.Result.Capabilities.CanRebootServer)
		assert.True(t, mResp.Result.Capabilities.CanDiscoverServers)
		assert.Equal(t, []string{"allocate_ip", "assign_ip", "release_ip"}, mResp.Result.Capabilities.RotationFlow)
		require.Len(t, mResp.Result.Fields, 3)
		assert.True(t, mResp.Result.Fields[2].Advanced)
		require.Len(t, mResp.Result.NodeFields, 5)
		assert.Equal(t, "server_id", mResp.Result.NodeFields[0].Key)
		assert.True(t, mResp.Result.NodeFields[0].Required)
		assert.Equal(t, "datacenter", mResp.Result.NodeFields[1].Key)
		assert.True(t, mResp.Result.NodeFields[1].Advanced)
		assert.Equal(t, "home_location", mResp.Result.NodeFields[2].Key)
		assert.Equal(t, "primary_ip_id_ipv4", mResp.Result.NodeFields[3].Key)
		assert.Equal(t, "primary_ip_id_ipv6", mResp.Result.NodeFields[4].Key)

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

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"reboot_server","config":{"api_token":"tok"},"payload":{"server_id":"srv-1"}}`), &out, false)
		require.Equal(t, 0, code)
		var rbResp struct {
			OK     bool         `json:"ok"`
			Result rebootResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &rbResp))
		assert.True(t, rbResp.OK)
		assert.True(t, rbResp.Result.Rebooted)
		assert.Equal(t, "srv-1", rbResp.Result.ServerID)
		assert.Equal(t, "ex-reboot-1", rbResp.Result.ActionID)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"rotate_ip","config":{"api_token":"tok"},"payload":{"family":"ipv4","server_id":"srv-1","primary_ip_id":"ex-ipv4-100"}}`), &out, false)
		require.Equal(t, 0, code)
		var rotResp struct {
			OK     bool           `json:"ok"`
			Result rotateIPResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &rotResp))
		assert.True(t, rotResp.OK)
		assert.Equal(t, exampleIPv4, rotResp.Result.NewIP)
		assert.Equal(t, prevExampleIPv4, rotResp.Result.OldIP)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"rotate_ip","config":{"api_token":"tok"},"payload":{"family":"ipv6","server_id":"srv-1"}}`), &out, false)
		require.Equal(t, 0, code)
		var rotV6Resp struct {
			OK     bool           `json:"ok"`
			Result rotateIPResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &rotV6Resp))
		assert.True(t, rotV6Resp.OK)
		assert.Equal(t, exampleIPv6, rotV6Resp.Result.NewIP)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"test","config":{"api_token":"tok","region":"us-east"}}`), &out, false)
		require.Equal(t, 0, code)
		var vmTestResp struct {
			OK     bool `json:"ok"`
			Result struct {
				OK          bool   `json:"ok"`
				Detail      string `json:"detail"`
				AccountHint string `json:"account_hint"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &vmTestResp))
		assert.True(t, vmTestResp.OK)
		assert.True(t, vmTestResp.Result.OK)
		assert.Equal(t, "us-east", vmTestResp.Result.AccountHint)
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
		assert.False(t, mResp.Result.Capabilities.CanRotateIP)
		assert.False(t, mResp.Result.Capabilities.CanRebootServer)
		assert.Empty(t, mResp.Result.Capabilities.RotationFlow)
		require.Len(t, mResp.Result.Fields, 2)
		assert.False(t, mResp.Result.Fields[1].Required)
		require.Len(t, mResp.Result.NodeFields, 2)
		assert.Equal(t, "record_name", mResp.Result.NodeFields[0].Key)
		assert.Equal(t, "zone_id", mResp.Result.NodeFields[1].Key)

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

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"test","config":{"api_token":"tok","zone_id":"zone-1"}}`), &out, true)
		require.Equal(t, 0, code)
		var dnsTestResp struct {
			OK     bool `json:"ok"`
			Result struct {
				OK          bool   `json:"ok"`
				Detail      string `json:"detail"`
				AccountHint string `json:"account_hint"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &dnsTestResp))
		assert.True(t, dnsTestResp.OK)
		assert.True(t, dnsTestResp.Result.OK)
		assert.Equal(t, "zone-1", dnsTestResp.Result.AccountHint)
	})

	t.Run("invalid protocol and config fail closed", func(t *testing.T) {
		var out bytes.Buffer
		code := run(strings.NewReader(`{"protocol_version":99,"action":"manifest"}`), &out, false)
		assert.Equal(t, 1, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"validate","config":{"api_token":"invalid-token"}}`), &out, false)
		assert.Equal(t, 1, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"test","config":{"api_token":"invalid-token"}}`), &out, false)
		assert.Equal(t, 1, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"reboot_server","config":{"api_token":"tok"},"payload":{"server_id":""}}`), &out, false)
		assert.Equal(t, 1, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"reboot_server","config":{"api_token":"tok","zone_id":"z"},"payload":{"server_id":"srv-1"}}`), &out, true)
		assert.Equal(t, 1, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"rotate_ip","config":{"api_token":"tok"},"payload":{"family":"ipv5","server_id":"srv-1"}}`), &out, false)
		assert.Equal(t, 1, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"rotate_ip","config":{"api_token":"tok","zone_id":"z"},"payload":{"family":"ipv4","server_id":"srv-1"}}`), &out, true)
		assert.Equal(t, 1, code)

		for _, trailingPayload := range []string{
			`{"protocol_version":1,"action":"manifest"} trailing`,
			`{"protocol_version":1,"action":"manifest"}{"extra":true}`,
		} {
			out.Reset()
			code = run(strings.NewReader(trailingPayload), &out, false)
			assert.Equal(t, 1, code)
			var errResp response
			require.NoError(t, json.Unmarshal(out.Bytes(), &errResp))
			assert.False(t, errResp.OK)
			assert.Contains(t, errResp.Error, "unexpected trailing data")
		}

		// Trailing whitespace alone remains valid.
		out.Reset()
		code = run(strings.NewReader("{\"protocol_version\":1,\"action\":\"manifest\"}  \n"), &out, false)
		assert.Equal(t, 0, code)
	})

	t.Run("server discovery list_servers and get_server", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer
		code := run(strings.NewReader(`{"protocol_version":1,"action":"list_servers","config":{"api_token":"tok"}}`), &out, false)
		require.Equal(t, 0, code)
		var listResp struct {
			OK     bool `json:"ok"`
			Result struct {
				Servers []cloudServer `json:"servers"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &listResp))
		assert.True(t, listResp.OK)
		require.Len(t, listResp.Result.Servers, 3)
		assert.Equal(t, "ex-srv-1", listResp.Result.Servers[0].ID)
		assert.Equal(t, prevExampleIPv4, listResp.Result.Servers[0].PublicIPv4)
		assert.Equal(t, "ex-srv-2", listResp.Result.Servers[1].ID)
		assert.Equal(t, "off", listResp.Result.Servers[1].Status)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"get_server","config":{"api_token":"tok"},"payload":{"server_id":"ex-srv-2"}}`), &out, false)
		require.Equal(t, 0, code)
		var getResp struct {
			OK     bool `json:"ok"`
			Result struct {
				Server cloudServer `json:"server"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(out.Bytes(), &getResp))
		assert.True(t, getResp.OK)
		assert.Equal(t, "ex-srv-2", getResp.Result.Server.ID)
		assert.Equal(t, exampleIPv4, getResp.Result.Server.PublicIPv4)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"get_server","config":{"api_token":"tok"},"payload":{"server_id":"missing"}}`), &out, false)
		assert.Equal(t, 1, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"list_servers","config":{"api_token":"tok"}}`), &out, true)
		assert.Equal(t, 1, code)

		out.Reset()
		code = run(strings.NewReader(`{"protocol_version":1,"action":"get_server","config":{"api_token":"tok"},"payload":{"server_id":"ex-srv-1"}}`), &out, true)
		assert.Equal(t, 1, code)
	})
}
