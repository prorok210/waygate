// Command waygate-provider-example is a standalone, zero-dependency reference
// external provider plugin implementing the Waygate JSON-over-stdio v1 protocol.
//
// By default it exposes the "example-vm" VM/IP allocation provider; pass -dns
// (or name the binary with "dns", e.g. waygate-provider-example-dns) to run
// as the "example-dns" DNS provider.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	protocolVersion = 1
	maxStdinBytes   = 1 << 20
	exampleIPv4     = "203.0.113.200"
	exampleIPv6     = "2001:db8::200"
	prevExampleIPv4 = "198.51.100.10"
	prevExampleIPv6 = "2001:db8::10"
	altExampleIPv4  = "192.0.2.10"
	altExampleIPv6  = "2001:db8:2::10"
)

type request struct {
	ProtocolVersion int               `json:"protocol_version"`
	Action          string            `json:"action"`
	Config          map[string]string `json:"config"`
	Payload         json.RawMessage   `json:"payload"`
}

type response struct {
	OK     bool   `json:"ok"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type capabilities struct {
	CanAllocateIP      bool     `json:"can_allocate_ip"`
	CanManageDNS       bool     `json:"can_manage_dns"`
	RequiresManualIP   bool     `json:"requires_manual_ip"`
	CanRotateIP        bool     `json:"can_rotate_ip"`
	CanRebootServer    bool     `json:"can_reboot_server"`
	CanDiscoverServers bool     `json:"can_discover_servers"`
	RotationFlow       []string `json:"rotation_flow,omitempty"`
}

type cloudServer struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Status        string `json:"status"`
	Datacenter    string `json:"datacenter,omitempty"`
	Location      string `json:"location,omitempty"`
	ServerType    string `json:"server_type,omitempty"`
	PublicIPv4    string `json:"public_ipv4,omitempty"`
	PublicIPv6    string `json:"public_ipv6,omitempty"`
	PrimaryIPv4ID string `json:"primary_ipv4_id,omitempty"`
	PrimaryIPv6ID string `json:"primary_ipv6_id,omitempty"`
}

type getServerPayload struct {
	ServerID string `json:"server_id"`
}

type fieldDescriptor struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Secret      bool     `json:"secret"`
	Required    bool     `json:"required"`
	Advanced    bool     `json:"advanced,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
}

type manifestResult struct {
	ProtocolVersion int               `json:"protocol_version"`
	Kind            string            `json:"kind"`
	Category        string            `json:"category"`
	DisplayName     string            `json:"display_name"`
	Description     string            `json:"description"`
	Capabilities    capabilities      `json:"capabilities"`
	Fields          []fieldDescriptor `json:"fields"`
	NodeFields      []fieldDescriptor `json:"node_fields,omitempty"`
}

type allocatePayload struct {
	Family   string `json:"family"`
	ServerID string `json:"server_id"`
	IPType   string `json:"ip_type"`
}

type allocatedIP struct {
	ID       string `json:"id"`
	IP       string `json:"ip"`
	Family   string `json:"family"`
	IPType   string `json:"ip_type,omitempty"`
	Assigned bool   `json:"assigned"`
	ServerID string `json:"server_id,omitempty"`
}

type assignPayload struct {
	IPID     string `json:"ip_id"`
	ServerID string `json:"server_id"`
}

type releasePayload struct {
	IPID string `json:"ip_id"`
}

type rebootPayload struct {
	ServerID string `json:"server_id"`
}

type rebootResult struct {
	ServerID string `json:"server_id"`
	ActionID string `json:"action_id"`
	Status   string `json:"status"`
	Rebooted bool   `json:"rebooted"`
}

type rotateIPPayload struct {
	Family      string `json:"family"`
	ServerID    string `json:"server_id"`
	PrimaryIPID string `json:"primary_ip_id"`
}

type rotateIPResult struct {
	OldIPID        string   `json:"old_ip_id"`
	OldIP          string   `json:"old_ip"`
	NewIPID        string   `json:"new_ip_id"`
	NewIP          string   `json:"new_ip"`
	Family         string   `json:"family"`
	ServerID       string   `json:"server_id"`
	StepsCompleted []string `json:"steps_completed"`
}

type dnsRecord struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     int    `json:"ttl"`
	Proxied *bool  `json:"proxied,omitempty"`
	Delete  bool   `json:"delete,omitempty"`
}

type dnsUpdatePayload struct {
	ZoneID  string      `json:"zone_id"`
	Records []dnsRecord `json:"records"`
}

type dnsRecordChange struct {
	ZoneID          string `json:"zone_id"`
	RecordID        string `json:"record_id"`
	Type            string `json:"type"`
	Name            string `json:"name"`
	Created         bool   `json:"created"`
	Deleted         bool   `json:"deleted,omitempty"`
	PreviousContent string `json:"previous_content"`
	PreviousTTL     int    `json:"previous_ttl"`
	PreviousProxied bool   `json:"previous_proxied"`
	NewContent      string `json:"new_content"`
	NewTTL          int    `json:"new_ttl"`
	NewProxied      bool   `json:"new_proxied"`
}

func main() {
	dnsFlag := flag.Bool("dns", false, "run as example-dns DNS provider")
	flag.Parse()

	dnsMode := *dnsFlag || strings.Contains(strings.ToLower(filepath.Base(os.Args[0])), "dns")
	os.Exit(run(os.Stdin, os.Stdout, dnsMode))
}

func run(r io.Reader, w io.Writer, dnsMode bool) int {
	raw, err := io.ReadAll(io.LimitReader(r, maxStdinBytes+1))
	if err != nil {
		return writeResp(w, response{OK: false, Error: "failed to read stdin"}, 1)
	}
	if int64(len(raw)) > maxStdinBytes {
		return writeResp(w, response{OK: false, Error: "request exceeds 1 MiB limit"}, 1)
	}

	var req request
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&req); err != nil {
		return writeResp(w, response{OK: false, Error: "invalid JSON request"}, 1)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return writeResp(w, response{OK: false, Error: "invalid JSON request: unexpected trailing data"}, 1)
	}
	if req.ProtocolVersion != protocolVersion {
		return writeResp(w, response{OK: false, Error: fmt.Sprintf("unsupported protocol_version %d", req.ProtocolVersion)}, 1)
	}

	resp := handleAction(req, dnsMode)
	code := 0
	if !resp.OK {
		code = 1
	}
	return writeResp(w, resp, code)
}

func writeResp(w io.Writer, resp response, exitCode int) int {
	enc := json.NewEncoder(w)
	if err := enc.Encode(resp); err != nil {
		return 1
	}
	return exitCode
}

func handleAction(req request, dnsMode bool) response {
	switch req.Action {
	case "manifest":
		return response{OK: true, Result: buildManifest(dnsMode)}
	case "validate":
		if err := validateConfig(req.Config, dnsMode); err != nil {
			return response{OK: false, Error: err.Error()}
		}
		return response{OK: true, Result: map[string]bool{"valid": true}}
	case "test":
		return handleTestConnection(req.Config, dnsMode)
	case "allocate_ip":
		return handleAllocateIP(req, dnsMode)
	case "assign_ip":
		return handleAssignIP(req, dnsMode)
	case "release_ip":
		return handleReleaseIP(req, dnsMode)
	case "reboot_server":
		return handleRebootServer(req, dnsMode)
	case "rotate_ip":
		return handleRotateIP(req, dnsMode)
	case "list_servers":
		return handleListServers(dnsMode)
	case "get_server":
		return handleGetServer(req, dnsMode)
	case "update_records":
		return handleUpdateRecords(req, dnsMode)
	default:
		return response{OK: false, Error: fmt.Sprintf("unsupported action %q", req.Action)}
	}
}

func buildManifest(dnsMode bool) manifestResult {
	if dnsMode {
		return manifestResult{
			ProtocolVersion: protocolVersion,
			Kind:            "example-dns",
			Category:        "dns",
			DisplayName:     "Example DNS Plugin",
			Description:     "Reference standalone JSON-over-stdio DNS provider plugin.",
			Capabilities:    capabilities{CanManageDNS: true},
			Fields: []fieldDescriptor{
				{Key: "api_token", Label: "API Token", Type: "password", Secret: true, Required: true, Placeholder: "example-dns-token"},
				{Key: "zone_id", Label: "Zone ID", Type: "text", Required: false, Placeholder: "zone-example-001"},
			},
			NodeFields: []fieldDescriptor{
				{Key: "record_name", Label: "Record Name", Type: "text", Placeholder: "edge-1.example.com"},
				{Key: "zone_id", Label: "Zone ID", Type: "text", Placeholder: "zone-example-001"},
			},
		}
	}
	return manifestResult{
		ProtocolVersion: protocolVersion,
		Kind:            "example-vm",
		Category:        "vm",
		DisplayName:     "Example Cloud VM Plugin",
		Description:     "Reference standalone JSON-over-stdio VM IP provider plugin.",
		Capabilities: capabilities{
			CanAllocateIP:      true,
			CanRotateIP:        true,
			CanRebootServer:    true,
			CanDiscoverServers: true,
			RotationFlow:       []string{"allocate_ip", "assign_ip", "release_ip"},
		},
		Fields: []fieldDescriptor{
			{Key: "api_token", Label: "API Token", Type: "password", Secret: true, Required: true, Placeholder: "example-vm-token"},
			{Key: "region", Label: "Region", Type: "select", Options: []string{"eu-central", "us-east"}},
			{Key: "endpoint", Label: "Endpoint", Type: "text", Advanced: true, Placeholder: "https://api.example.com"},
		},
		NodeFields: []fieldDescriptor{
			{Key: "server_id", Label: "Server ID", Type: "text", Required: true, Placeholder: "ex-srv-1"},
			{Key: "datacenter", Label: "Datacenter", Type: "text", Advanced: true, Placeholder: "eu-central-dc1"},
			{Key: "home_location", Label: "Home Location", Type: "text", Advanced: true, Placeholder: "eu-central"},
			{Key: "primary_ip_id_ipv4", Label: "Primary IPv4 ID", Type: "text", Advanced: true, Placeholder: "ex-ipv4-100"},
			{Key: "primary_ip_id_ipv6", Label: "Primary IPv6 ID", Type: "text", Advanced: true, Placeholder: "ex-ipv6-100"},
		},
	}
}

func validateConfig(cfg map[string]string, dnsMode bool) error {
	tok := strings.TrimSpace(cfg["api_token"])
	if tok == "" {
		return fmt.Errorf("api_token is required")
	}
	if tok == "invalid-token" {
		return fmt.Errorf("api_token rejected by provider")
	}
	if dnsMode {
		return nil
	}
	if region := strings.TrimSpace(cfg["region"]); region != "" && region != "eu-central" && region != "us-east" {
		return fmt.Errorf("unsupported region %q", region)
	}
	return nil
}

func handleTestConnection(cfg map[string]string, dnsMode bool) response {
	if err := validateConfig(cfg, dnsMode); err != nil {
		return response{OK: false, Error: err.Error()}
	}
	if dnsMode {
		hint := strings.TrimSpace(cfg["zone_id"])
		if hint == "" {
			hint = "token active"
		}
		return response{
			OK: true,
			Result: map[string]any{
				"ok":           true,
				"detail":       "Example DNS plugin connection verified",
				"account_hint": hint,
			},
		}
	}
	hint := strings.TrimSpace(cfg["region"])
	if hint == "" {
		hint = "example-vm"
	}
	return response{
		OK: true,
		Result: map[string]any{
			"ok":           true,
			"detail":       "Example VM plugin connection verified",
			"account_hint": hint,
		},
	}
}

func handleAllocateIP(req request, dnsMode bool) response {
	if dnsMode {
		return response{OK: false, Error: "allocate_ip is not supported in dns mode"}
	}
	var p allocatePayload
	if len(req.Payload) > 0 {
		if err := json.Unmarshal(req.Payload, &p); err != nil {
			return response{OK: false, Error: "invalid allocate_ip payload"}
		}
	}
	switch p.Family {
	case "ipv4":
		return response{OK: true, Result: allocatedIP{
			ID:       "ex-ipv4-200",
			IP:       exampleIPv4,
			Family:   "ipv4",
			IPType:   p.IPType,
			Assigned: false,
			ServerID: p.ServerID,
		}}
	case "ipv6":
		return response{OK: true, Result: allocatedIP{
			ID:       "ex-ipv6-200",
			IP:       exampleIPv6,
			Family:   "ipv6",
			IPType:   p.IPType,
			Assigned: false,
			ServerID: p.ServerID,
		}}
	default:
		return response{OK: false, Error: "family must be ipv4 or ipv6"}
	}
}

func handleAssignIP(req request, dnsMode bool) response {
	if dnsMode {
		return response{OK: false, Error: "assign_ip is not supported in dns mode"}
	}
	var p assignPayload
	if err := json.Unmarshal(req.Payload, &p); err != nil {
		return response{OK: false, Error: "invalid assign_ip payload"}
	}
	if strings.TrimSpace(p.IPID) == "" || strings.TrimSpace(p.ServerID) == "" {
		return response{OK: false, Error: "ip_id and server_id are required"}
	}
	return response{OK: true, Result: map[string]bool{"assigned": true}}
}

func handleReleaseIP(req request, dnsMode bool) response {
	if dnsMode {
		return response{OK: false, Error: "release_ip is not supported in dns mode"}
	}
	var p releasePayload
	if err := json.Unmarshal(req.Payload, &p); err != nil {
		return response{OK: false, Error: "invalid release_ip payload"}
	}
	if strings.TrimSpace(p.IPID) == "" {
		return response{OK: false, Error: "ip_id is required"}
	}
	return response{OK: true, Result: map[string]bool{"released": true}}
}

func handleRebootServer(req request, dnsMode bool) response {
	if dnsMode {
		return response{OK: false, Error: "reboot_server is not supported in dns mode"}
	}
	var p rebootPayload
	if err := json.Unmarshal(req.Payload, &p); err != nil {
		return response{OK: false, Error: "invalid reboot_server payload"}
	}
	serverID := strings.TrimSpace(p.ServerID)
	if serverID == "" {
		return response{OK: false, Error: "server_id is required"}
	}
	return response{OK: true, Result: rebootResult{
		ServerID: serverID,
		ActionID: "ex-reboot-1",
		Status:   "success",
		Rebooted: true,
	}}
}

func handleRotateIP(req request, dnsMode bool) response {
	if dnsMode {
		return response{OK: false, Error: "rotate_ip is not supported in dns mode"}
	}
	var p rotateIPPayload
	if err := json.Unmarshal(req.Payload, &p); err != nil {
		return response{OK: false, Error: "invalid rotate_ip payload"}
	}
	serverID := strings.TrimSpace(p.ServerID)
	if serverID == "" {
		return response{OK: false, Error: "server_id is required"}
	}
	family := strings.ToLower(strings.TrimSpace(p.Family))
	if family == "" {
		family = "ipv4"
	}
	oldIPID := strings.TrimSpace(p.PrimaryIPID)
	var oldIP, newIP, newIPID string
	switch family {
	case "ipv4":
		if oldIPID == "" {
			oldIPID = "ex-ipv4-100"
		}
		oldIP = prevExampleIPv4
		newIP = exampleIPv4
		newIPID = "ex-ipv4-200"
	case "ipv6":
		if oldIPID == "" {
			oldIPID = "ex-ipv6-100"
		}
		oldIP = prevExampleIPv6
		newIP = exampleIPv6
		newIPID = "ex-ipv6-200"
	default:
		return response{OK: false, Error: "family must be ipv4 or ipv6"}
	}
	return response{OK: true, Result: rotateIPResult{
		OldIPID:        oldIPID,
		OldIP:          oldIP,
		NewIPID:        newIPID,
		NewIP:          newIP,
		Family:         family,
		ServerID:       serverID,
		StepsCompleted: []string{"allocate_ip", "assign_ip", "release_ip"},
	}}
}

func exampleServers() []cloudServer {
	return []cloudServer{
		{
			ID:            "ex-srv-1",
			Name:          "example-eu-edge-1",
			Status:        "running",
			Datacenter:    "eu-central-dc1",
			Location:      "eu-central",
			ServerType:    "ex-vcpu-2",
			PublicIPv4:    prevExampleIPv4,
			PublicIPv6:    prevExampleIPv6,
			PrimaryIPv4ID: "ex-ipv4-100",
			PrimaryIPv6ID: "ex-ipv6-100",
		},
		{
			ID:            "ex-srv-2",
			Name:          "example-us-edge-2",
			Status:        "off",
			Datacenter:    "us-east-dc2",
			Location:      "us-east",
			ServerType:    "ex-vcpu-4",
			PublicIPv4:    exampleIPv4,
			PublicIPv6:    exampleIPv6,
			PrimaryIPv4ID: "ex-ipv4-200",
			PrimaryIPv6ID: "ex-ipv6-200",
		},
		{
			ID:            "ex-srv-3",
			Name:          "example-eu-relay-3",
			Status:        "running",
			Datacenter:    "eu-central-dc2",
			Location:      "eu-central",
			ServerType:    "ex-vcpu-2",
			PublicIPv4:    altExampleIPv4,
			PublicIPv6:    altExampleIPv6,
			PrimaryIPv4ID: "ex-ipv4-300",
			PrimaryIPv6ID: "ex-ipv6-300",
		},
	}
}

func handleListServers(dnsMode bool) response {
	if dnsMode {
		return response{OK: false, Error: "list_servers is not supported in dns mode"}
	}
	return response{OK: true, Result: map[string]any{"servers": exampleServers()}}
}

func handleGetServer(req request, dnsMode bool) response {
	if dnsMode {
		return response{OK: false, Error: "get_server is not supported in dns mode"}
	}
	var p getServerPayload
	if len(req.Payload) > 0 {
		if err := json.Unmarshal(req.Payload, &p); err != nil {
			return response{OK: false, Error: "invalid get_server payload"}
		}
	}
	serverID := strings.TrimSpace(p.ServerID)
	if serverID == "" {
		return response{OK: false, Error: "server_id is required"}
	}
	for _, srv := range exampleServers() {
		if srv.ID == serverID {
			return response{OK: true, Result: map[string]any{"server": srv}}
		}
	}
	return response{OK: false, Error: fmt.Sprintf("server %q not found", serverID)}
}

func handleUpdateRecords(req request, dnsMode bool) response {
	if !dnsMode {
		return response{OK: false, Error: "update_records is only supported in dns mode"}
	}
	var p dnsUpdatePayload
	if err := json.Unmarshal(req.Payload, &p); err != nil {
		return response{OK: false, Error: "invalid update_records payload"}
	}
	if len(p.Records) == 0 {
		return response{OK: false, Error: "records must be non-empty"}
	}
	zoneID := strings.TrimSpace(p.ZoneID)
	if zoneID == "" {
		zoneID = strings.TrimSpace(req.Config["zone_id"])
	}
	if zoneID == "" {
		zoneID = "zone-example-001"
	}

	changes := make([]dnsRecordChange, 0, len(p.Records))
	for i, rec := range p.Records {
		prev := prevExampleIPv4
		if strings.EqualFold(rec.Type, "AAAA") {
			prev = prevExampleIPv6
		}
		ttl := rec.TTL
		if ttl <= 0 {
			ttl = 120
		}
		proxied := false
		if rec.Proxied != nil {
			proxied = *rec.Proxied
		}
		changes = append(changes, dnsRecordChange{
			ZoneID:          zoneID,
			RecordID:        fmt.Sprintf("ex-rec-%d", i+1),
			Type:            strings.ToUpper(rec.Type),
			Name:            rec.Name,
			Created:         false,
			Deleted:         rec.Delete,
			PreviousContent: prev,
			PreviousTTL:     120,
			PreviousProxied: false,
			NewContent:      rec.Content,
			NewTTL:          ttl,
			NewProxied:      proxied,
		})
	}
	return response{OK: true, Result: map[string]any{"changes": changes}}
}
