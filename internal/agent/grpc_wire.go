package agent

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"google.golang.org/grpc/mem"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/prorok210/waygate/internal/proto"
)

const (
	grpcMethodAlterInbound         = "/xray.app.proxyman.command.HandlerService/AlterInbound"
	grpcMethodQueryStats           = "/xray.app.stats.command.StatsService/QueryStats"
	grpcMethodGetAllOnlineUsers    = "/xray.app.stats.command.StatsService/GetAllOnlineUsers"
	grpcMethodGetStatsOnlineIPList = "/xray.app.stats.command.StatsService/GetStatsOnlineIpList"

	typeNameAddUserOperation    = "xray.app.proxyman.command.AddUserOperation"
	typeNameRemoveUserOperation = "xray.app.proxyman.command.RemoveUserOperation"
	typeNameVLESSAccount        = "xray.proxy.vless.Account"
)

// rawMessage transports pre-encoded protobuf wire payloads over standard gRPC.
type rawMessage struct {
	data []byte
}

// rawProtoCodec implements grpc/encoding.CodecV2 with content-subtype "proto"
// so wire payloads are 100% compatible with Xray-core's protobuf gRPC server
// without importing the heavy xtls/xray-core module.
type rawProtoCodec struct{}

func (rawProtoCodec) Name() string { return "proto" }

func (rawProtoCodec) Marshal(v any) (mem.BufferSlice, error) {
	m, ok := v.(*rawMessage)
	if !ok {
		return nil, fmt.Errorf("agent: unexpected gRPC message type %T", v)
	}
	if m == nil || len(m.data) == 0 {
		return mem.BufferSlice{}, nil
	}
	return mem.BufferSlice{mem.SliceBuffer(slices.Clone(m.data))}, nil
}

func (rawProtoCodec) Unmarshal(data mem.BufferSlice, v any) error {
	m, ok := v.(*rawMessage)
	if !ok {
		return fmt.Errorf("agent: unexpected gRPC message target %T", v)
	}
	if m == nil {
		return errors.New("agent: nil gRPC message target")
	}
	m.data = data.Materialize()
	return nil
}

type xrayTypedMessage struct {
	Type  string
	Value []byte
}

type xrayAlterInboundRequest struct {
	Tag       string
	Operation xrayTypedMessage
}

type xrayUserProto struct {
	Level   uint32
	Email   string
	Account xrayTypedMessage
}

type xrayVLESSAccount struct {
	ID         string
	Flow       string
	Encryption string
}

type xrayQueryStatsRequest struct {
	Pattern string
	Reset   bool
}

type xrayGetStatsRequest struct {
	Name  string
	Reset bool
}

type xrayOnlineIPListResponse struct {
	Name string
	IPs  map[string]int64
}

type xrayStat struct {
	Name  string
	Value int64
}

func encodeTypedMessage(tm xrayTypedMessage) []byte {
	var b []byte
	if tm.Type != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, tm.Type)
	}
	if len(tm.Value) > 0 {
		b = protowire.AppendTag(b, 2, protowire.BytesType)
		b = protowire.AppendBytes(b, tm.Value)
	}
	return b
}

func decodeTypedMessage(b []byte) (xrayTypedMessage, error) {
	var tm xrayTypedMessage
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return xrayTypedMessage{}, protowire.ParseError(n)
		}
		b = b[n:]
		switch num {
		case 1:
			if typ != protowire.BytesType {
				return xrayTypedMessage{}, fmt.Errorf("TypedMessage.type has unexpected wire type %d", typ)
			}
			v, m := protowire.ConsumeString(b)
			if m < 0 {
				return xrayTypedMessage{}, protowire.ParseError(m)
			}
			tm.Type = v
			b = b[m:]
		case 2:
			if typ != protowire.BytesType {
				return xrayTypedMessage{}, fmt.Errorf("TypedMessage.value has unexpected wire type %d", typ)
			}
			v, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return xrayTypedMessage{}, protowire.ParseError(m)
			}
			tm.Value = slices.Clone(v)
			b = b[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return xrayTypedMessage{}, protowire.ParseError(m)
			}
			b = b[m:]
		}
	}
	return tm, nil
}

func encodeVLESSAccount(acc xrayVLESSAccount) []byte {
	var b []byte
	if acc.ID != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, acc.ID)
	}
	if acc.Flow != "" {
		b = protowire.AppendTag(b, 2, protowire.BytesType)
		b = protowire.AppendString(b, acc.Flow)
	}
	if acc.Encryption != "" {
		b = protowire.AppendTag(b, 3, protowire.BytesType)
		b = protowire.AppendString(b, acc.Encryption)
	}
	return b
}

func consumeWireString(b []byte, typ protowire.Type, field string) (string, []byte, error) {
	if typ != protowire.BytesType {
		return "", nil, fmt.Errorf("%s unexpected wire type %d", field, typ)
	}
	v, m := protowire.ConsumeString(b)
	if m < 0 {
		return "", nil, protowire.ParseError(m)
	}
	return v, b[m:], nil
}

func consumeWireBytes(b []byte, typ protowire.Type, field string) ([]byte, []byte, error) {
	if typ != protowire.BytesType {
		return nil, nil, fmt.Errorf("%s unexpected wire type %d", field, typ)
	}
	v, m := protowire.ConsumeBytes(b)
	if m < 0 {
		return nil, nil, protowire.ParseError(m)
	}
	return v, b[m:], nil
}

func consumeWireVarint(b []byte, typ protowire.Type, field string) (uint64, []byte, error) {
	if typ != protowire.VarintType {
		return 0, nil, fmt.Errorf("%s unexpected wire type %d", field, typ)
	}
	v, m := protowire.ConsumeVarint(b)
	if m < 0 {
		return 0, nil, protowire.ParseError(m)
	}
	return v, b[m:], nil
}

func skipWireField(b []byte, num protowire.Number, typ protowire.Type) ([]byte, error) {
	m := protowire.ConsumeFieldValue(num, typ, b)
	if m < 0 {
		return nil, protowire.ParseError(m)
	}
	return b[m:], nil
}

func decodeVLESSAccount(b []byte) (xrayVLESSAccount, error) {
	var acc xrayVLESSAccount
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return xrayVLESSAccount{}, protowire.ParseError(n)
		}
		b = b[n:]
		var err error
		switch num {
		case 1:
			acc.ID, b, err = consumeWireString(b, typ, "vless.Account.id")
		case 2:
			acc.Flow, b, err = consumeWireString(b, typ, "vless.Account.flow")
		case 3:
			acc.Encryption, b, err = consumeWireString(b, typ, "vless.Account.encryption")
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return xrayVLESSAccount{}, err
		}
	}
	return acc, nil
}

func encodeProtocolUser(u xrayUserProto) []byte {
	var b []byte
	if u.Level != 0 {
		b = protowire.AppendTag(b, 1, protowire.VarintType)
		b = protowire.AppendVarint(b, uint64(u.Level))
	}
	if u.Email != "" {
		b = protowire.AppendTag(b, 2, protowire.BytesType)
		b = protowire.AppendString(b, u.Email)
	}
	accountBytes := encodeTypedMessage(u.Account)
	if len(accountBytes) > 0 {
		b = protowire.AppendTag(b, 3, protowire.BytesType)
		b = protowire.AppendBytes(b, accountBytes)
	}
	return b
}

func decodeProtocolUser(b []byte) (xrayUserProto, error) {
	var u xrayUserProto
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return xrayUserProto{}, protowire.ParseError(n)
		}
		b = b[n:]
		var err error
		switch num {
		case 1:
			var v uint64
			v, b, err = consumeWireVarint(b, typ, "protocol.User.level")
			if err == nil {
				if v > math.MaxUint32 {
					return xrayUserProto{}, fmt.Errorf("protocol.User.level overflows uint32: %d", v)
				}
				u.Level = uint32(v)
			}
		case 2:
			u.Email, b, err = consumeWireString(b, typ, "protocol.User.email")
		case 3:
			var raw []byte
			raw, b, err = consumeWireBytes(b, typ, "protocol.User.account")
			if err == nil {
				u.Account, err = decodeTypedMessage(raw)
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return xrayUserProto{}, err
		}
	}
	return u, nil
}

func encodeAddUserOperation(user proto.XrayUser) []byte {
	accountBytes := encodeVLESSAccount(xrayVLESSAccount{
		ID:   user.UUID,
		Flow: user.Flow,
	})
	userBytes := encodeProtocolUser(xrayUserProto{
		Level: 0,
		Email: user.Email,
		Account: xrayTypedMessage{
			Type:  typeNameVLESSAccount,
			Value: accountBytes,
		},
	})
	var b []byte
	if len(userBytes) > 0 {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendBytes(b, userBytes)
	}
	return b
}

func decodeAddUserOperation(b []byte) (xrayUserProto, error) {
	var u xrayUserProto
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return xrayUserProto{}, protowire.ParseError(n)
		}
		b = b[n:]
		switch num {
		case 1:
			if typ != protowire.BytesType {
				return xrayUserProto{}, fmt.Errorf("AddUserOperation.user unexpected wire type %d", typ)
			}
			raw, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return xrayUserProto{}, protowire.ParseError(m)
			}
			parsed, err := decodeProtocolUser(raw)
			if err != nil {
				return xrayUserProto{}, err
			}
			u = parsed
			b = b[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return xrayUserProto{}, protowire.ParseError(m)
			}
			b = b[m:]
		}
	}
	return u, nil
}

func encodeRemoveUserOperation(email string) []byte {
	var b []byte
	if email != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, email)
	}
	return b
}

func decodeRemoveUserOperation(b []byte) (string, error) {
	var email string
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return "", protowire.ParseError(n)
		}
		b = b[n:]
		switch num {
		case 1:
			if typ != protowire.BytesType {
				return "", fmt.Errorf("RemoveUserOperation.email unexpected wire type %d", typ)
			}
			v, m := protowire.ConsumeString(b)
			if m < 0 {
				return "", protowire.ParseError(m)
			}
			email = v
			b = b[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return "", protowire.ParseError(m)
			}
			b = b[m:]
		}
	}
	return email, nil
}

func encodeAlterInboundRequest(req xrayAlterInboundRequest) []byte {
	var b []byte
	if req.Tag != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, req.Tag)
	}
	opBytes := encodeTypedMessage(req.Operation)
	if len(opBytes) > 0 {
		b = protowire.AppendTag(b, 2, protowire.BytesType)
		b = protowire.AppendBytes(b, opBytes)
	}
	return b
}

func decodeAlterInboundRequest(b []byte) (xrayAlterInboundRequest, error) {
	var req xrayAlterInboundRequest
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return xrayAlterInboundRequest{}, protowire.ParseError(n)
		}
		b = b[n:]
		switch num {
		case 1:
			if typ != protowire.BytesType {
				return xrayAlterInboundRequest{}, fmt.Errorf("AlterInboundRequest.tag unexpected wire type %d", typ)
			}
			v, m := protowire.ConsumeString(b)
			if m < 0 {
				return xrayAlterInboundRequest{}, protowire.ParseError(m)
			}
			req.Tag = v
			b = b[m:]
		case 2:
			if typ != protowire.BytesType {
				return xrayAlterInboundRequest{}, fmt.Errorf("AlterInboundRequest.operation unexpected wire type %d", typ)
			}
			raw, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return xrayAlterInboundRequest{}, protowire.ParseError(m)
			}
			tm, err := decodeTypedMessage(raw)
			if err != nil {
				return xrayAlterInboundRequest{}, err
			}
			req.Operation = tm
			b = b[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return xrayAlterInboundRequest{}, protowire.ParseError(m)
			}
			b = b[m:]
		}
	}
	return req, nil
}

func encodeAlterInboundAddUser(tag string, user proto.XrayUser) []byte {
	return encodeAlterInboundRequest(xrayAlterInboundRequest{
		Tag: tag,
		Operation: xrayTypedMessage{
			Type:  typeNameAddUserOperation,
			Value: encodeAddUserOperation(user),
		},
	})
}

func encodeAlterInboundRemoveUser(tag, email string) []byte {
	return encodeAlterInboundRequest(xrayAlterInboundRequest{
		Tag: tag,
		Operation: xrayTypedMessage{
			Type:  typeNameRemoveUserOperation,
			Value: encodeRemoveUserOperation(email),
		},
	})
}

func encodeQueryStatsRequest(req xrayQueryStatsRequest) []byte {
	var b []byte
	if req.Pattern != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, req.Pattern)
	}
	if req.Reset {
		b = protowire.AppendTag(b, 2, protowire.VarintType)
		b = protowire.AppendVarint(b, 1)
	}
	return b
}

func decodeQueryStatsRequest(b []byte) (xrayQueryStatsRequest, error) {
	var req xrayQueryStatsRequest
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return xrayQueryStatsRequest{}, protowire.ParseError(n)
		}
		b = b[n:]
		switch num {
		case 1:
			if typ != protowire.BytesType {
				return xrayQueryStatsRequest{}, fmt.Errorf("QueryStatsRequest.pattern unexpected wire type %d", typ)
			}
			v, m := protowire.ConsumeString(b)
			if m < 0 {
				return xrayQueryStatsRequest{}, protowire.ParseError(m)
			}
			req.Pattern = v
			b = b[m:]
		case 2:
			if typ != protowire.VarintType {
				return xrayQueryStatsRequest{}, fmt.Errorf("QueryStatsRequest.reset unexpected wire type %d", typ)
			}
			v, m := protowire.ConsumeVarint(b)
			if m < 0 {
				return xrayQueryStatsRequest{}, protowire.ParseError(m)
			}
			req.Reset = v != 0
			b = b[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return xrayQueryStatsRequest{}, protowire.ParseError(m)
			}
			b = b[m:]
		}
	}
	return req, nil
}

func encodeQueryStatsResponse(stats []xrayStat) []byte {
	var b []byte
	for _, st := range stats {
		var sb []byte
		if st.Name != "" {
			sb = protowire.AppendTag(sb, 1, protowire.BytesType)
			sb = protowire.AppendString(sb, st.Name)
		}
		if st.Value != 0 {
			sb = protowire.AppendTag(sb, 2, protowire.VarintType)
			//nolint:gosec // G115: protobuf int64 wire format encodes two's-complement bit pattern as uint64 varint
			sb = protowire.AppendVarint(sb, uint64(st.Value))
		}
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendBytes(b, sb)
	}
	return b
}

func decodeQueryStatsResponse(b []byte) ([]xrayStat, error) {
	var stats []xrayStat
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		b = b[n:]
		switch num {
		case 1:
			if typ != protowire.BytesType {
				return nil, fmt.Errorf("QueryStatsResponse.stat unexpected wire type %d", typ)
			}
			raw, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			st, err := decodeStat(raw)
			if err != nil {
				return nil, err
			}
			stats = append(stats, st)
			b = b[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return nil, protowire.ParseError(m)
			}
			b = b[m:]
		}
	}
	return stats, nil
}

func decodeStat(b []byte) (xrayStat, error) {
	var st xrayStat
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return xrayStat{}, protowire.ParseError(n)
		}
		b = b[n:]
		switch num {
		case 1:
			if typ != protowire.BytesType {
				return xrayStat{}, fmt.Errorf("stat.name unexpected wire type %d", typ)
			}
			v, m := protowire.ConsumeString(b)
			if m < 0 {
				return xrayStat{}, protowire.ParseError(m)
			}
			st.Name = v
			b = b[m:]
		case 2:
			if typ != protowire.VarintType {
				return xrayStat{}, fmt.Errorf("stat.value unexpected wire type %d", typ)
			}
			v, m := protowire.ConsumeVarint(b)
			if m < 0 {
				return xrayStat{}, protowire.ParseError(m)
			}
			//nolint:gosec // G115: protobuf int64 wire format decodes two's-complement uint64 varint back to int64
			st.Value = int64(v)
			b = b[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return xrayStat{}, protowire.ParseError(m)
			}
			b = b[m:]
		}
	}
	return st, nil
}

func encodeGetStatsRequest(req xrayGetStatsRequest) []byte {
	var b []byte
	if req.Name != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, req.Name)
	}
	if req.Reset {
		b = protowire.AppendTag(b, 2, protowire.VarintType)
		b = protowire.AppendVarint(b, 1)
	}
	return b
}

func decodeGetStatsRequest(b []byte) (xrayGetStatsRequest, error) {
	var req xrayGetStatsRequest
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return xrayGetStatsRequest{}, protowire.ParseError(n)
		}
		b = b[n:]
		var err error
		switch num {
		case 1:
			req.Name, b, err = consumeWireString(b, typ, "GetStatsRequest.name")
		case 2:
			var v uint64
			v, b, err = consumeWireVarint(b, typ, "GetStatsRequest.reset")
			if err == nil {
				req.Reset = v != 0
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return xrayGetStatsRequest{}, err
		}
	}
	return req, nil
}

func encodeGetAllOnlineUsersResponse(users []string) []byte {
	var b []byte
	for _, u := range users {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, u)
	}
	return b
}

func decodeGetAllOnlineUsersResponse(b []byte) ([]string, error) {
	var users []string
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, protowire.ParseError(n)
		}
		b = b[n:]
		var err error
		switch num {
		case 1:
			var u string
			u, b, err = consumeWireString(b, typ, "GetAllOnlineUsersResponse.users")
			if err == nil {
				users = append(users, u)
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return nil, err
		}
	}
	return users, nil
}

func encodeGetStatsOnlineIPListResponse(resp xrayOnlineIPListResponse) []byte {
	var b []byte
	if resp.Name != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, resp.Name)
	}
	for ip, ts := range resp.IPs {
		var entry []byte
		if ip != "" {
			entry = protowire.AppendTag(entry, 1, protowire.BytesType)
			entry = protowire.AppendString(entry, ip)
		}
		if ts != 0 {
			entry = protowire.AppendTag(entry, 2, protowire.VarintType)
			//nolint:gosec // G115: protobuf int64 wire format encodes two's-complement bit pattern as uint64 varint
			entry = protowire.AppendVarint(entry, uint64(ts))
		}
		b = protowire.AppendTag(b, 2, protowire.BytesType)
		b = protowire.AppendBytes(b, entry)
	}
	return b
}

func decodeGetStatsOnlineIPListResponse(b []byte) (xrayOnlineIPListResponse, error) {
	resp := xrayOnlineIPListResponse{IPs: make(map[string]int64)}
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return xrayOnlineIPListResponse{}, protowire.ParseError(n)
		}
		b = b[n:]
		var err error
		switch num {
		case 1:
			resp.Name, b, err = consumeWireString(b, typ, "GetStatsOnlineIpListResponse.name")
		case 2:
			var raw []byte
			raw, b, err = consumeWireBytes(b, typ, "GetStatsOnlineIpListResponse.ips")
			if err == nil {
				var k string
				var v int64
				k, v, err = decodeStringInt64MapEntry(raw)
				if err == nil && k != "" {
					resp.IPs[k] = v
				}
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return xrayOnlineIPListResponse{}, err
		}
	}
	return resp, nil
}

func decodeStringInt64MapEntry(b []byte) (string, int64, error) {
	var key string
	var val int64
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return "", 0, protowire.ParseError(n)
		}
		b = b[n:]
		var err error
		switch num {
		case 1:
			key, b, err = consumeWireString(b, typ, "ips.key")
		case 2:
			var raw uint64
			raw, b, err = consumeWireVarint(b, typ, "ips.value")
			if err == nil {
				//nolint:gosec // G115: protobuf int64 wire format decodes two's-complement uint64 varint back to int64
				val = int64(raw)
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return "", 0, err
		}
	}
	return key, val, nil
}
