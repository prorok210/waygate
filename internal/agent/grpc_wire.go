package agent

import (
	"fmt"
	"math"
	"slices"

	"github.com/prorok210/waygate/internal/agent/h2cgrpc"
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
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, tm.Type)
	}
	if len(tm.Value) > 0 {
		b = h2cgrpc.AppendTag(b, 2, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendBytes(b, tm.Value)
	}
	return b
}

func decodeTypedMessage(b []byte) (xrayTypedMessage, error) {
	var tm xrayTypedMessage
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return xrayTypedMessage{}, err
		}
		b = b[n:]
		switch num {
		case 1:
			tm.Type, b, err = consumeWireString(b, typ, "TypedMessage.type")
		case 2:
			var raw []byte
			raw, b, err = consumeWireBytes(b, typ, "TypedMessage.value")
			if err == nil {
				tm.Value = slices.Clone(raw)
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return xrayTypedMessage{}, err
		}
	}
	return tm, nil
}

func encodeVLESSAccount(acc xrayVLESSAccount) []byte {
	var b []byte
	if acc.ID != "" {
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, acc.ID)
	}
	if acc.Flow != "" {
		b = h2cgrpc.AppendTag(b, 2, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, acc.Flow)
	}
	if acc.Encryption != "" {
		b = h2cgrpc.AppendTag(b, 3, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, acc.Encryption)
	}
	return b
}

func consumeWireString(b []byte, typ h2cgrpc.WireType, field string) (string, []byte, error) {
	if typ != h2cgrpc.WireBytes {
		return "", nil, fmt.Errorf("%s unexpected wire type %d", field, typ)
	}
	v, m, err := h2cgrpc.ConsumeString(b)
	if err != nil {
		return "", nil, err
	}
	return v, b[m:], nil
}

func consumeWireBytes(b []byte, typ h2cgrpc.WireType, field string) ([]byte, []byte, error) {
	if typ != h2cgrpc.WireBytes {
		return nil, nil, fmt.Errorf("%s unexpected wire type %d", field, typ)
	}
	v, m, err := h2cgrpc.ConsumeBytes(b)
	if err != nil {
		return nil, nil, err
	}
	return v, b[m:], nil
}

func consumeWireVarint(b []byte, typ h2cgrpc.WireType, field string) (uint64, []byte, error) {
	if typ != h2cgrpc.WireVarint {
		return 0, nil, fmt.Errorf("%s unexpected wire type %d", field, typ)
	}
	v, m, err := h2cgrpc.ConsumeVarint(b)
	if err != nil {
		return 0, nil, err
	}
	return v, b[m:], nil
}

func skipWireField(b []byte, num int32, typ h2cgrpc.WireType) ([]byte, error) {
	m, err := h2cgrpc.SkipFieldValue(b, num, typ)
	if err != nil {
		return nil, err
	}
	return b[m:], nil
}

func decodeVLESSAccount(b []byte) (xrayVLESSAccount, error) {
	var acc xrayVLESSAccount
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return xrayVLESSAccount{}, err
		}
		b = b[n:]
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
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireVarint)
		b = h2cgrpc.AppendVarint(b, uint64(u.Level))
	}
	if u.Email != "" {
		b = h2cgrpc.AppendTag(b, 2, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, u.Email)
	}
	accountBytes := encodeTypedMessage(u.Account)
	if len(accountBytes) > 0 {
		b = h2cgrpc.AppendTag(b, 3, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendBytes(b, accountBytes)
	}
	return b
}

func decodeProtocolUser(b []byte) (xrayUserProto, error) {
	var u xrayUserProto
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return xrayUserProto{}, err
		}
		b = b[n:]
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
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendBytes(b, userBytes)
	}
	return b
}

func decodeAddUserOperation(b []byte) (xrayUserProto, error) {
	var u xrayUserProto
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return xrayUserProto{}, err
		}
		b = b[n:]
		switch num {
		case 1:
			var raw []byte
			raw, b, err = consumeWireBytes(b, typ, "AddUserOperation.user")
			if err == nil {
				u, err = decodeProtocolUser(raw)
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

func encodeRemoveUserOperation(email string) []byte {
	var b []byte
	if email != "" {
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, email)
	}
	return b
}

func decodeRemoveUserOperation(b []byte) (string, error) {
	var email string
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return "", err
		}
		b = b[n:]
		switch num {
		case 1:
			email, b, err = consumeWireString(b, typ, "RemoveUserOperation.email")
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return "", err
		}
	}
	return email, nil
}

func encodeAlterInboundRequest(req xrayAlterInboundRequest) []byte {
	var b []byte
	if req.Tag != "" {
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, req.Tag)
	}
	opBytes := encodeTypedMessage(req.Operation)
	if len(opBytes) > 0 {
		b = h2cgrpc.AppendTag(b, 2, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendBytes(b, opBytes)
	}
	return b
}

func decodeAlterInboundRequest(b []byte) (xrayAlterInboundRequest, error) {
	var req xrayAlterInboundRequest
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return xrayAlterInboundRequest{}, err
		}
		b = b[n:]
		switch num {
		case 1:
			req.Tag, b, err = consumeWireString(b, typ, "AlterInboundRequest.tag")
		case 2:
			var raw []byte
			raw, b, err = consumeWireBytes(b, typ, "AlterInboundRequest.operation")
			if err == nil {
				req.Operation, err = decodeTypedMessage(raw)
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return xrayAlterInboundRequest{}, err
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
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, req.Pattern)
	}
	if req.Reset {
		b = h2cgrpc.AppendTag(b, 2, h2cgrpc.WireVarint)
		b = h2cgrpc.AppendVarint(b, 1)
	}
	return b
}

func decodeQueryStatsRequest(b []byte) (xrayQueryStatsRequest, error) {
	var req xrayQueryStatsRequest
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return xrayQueryStatsRequest{}, err
		}
		b = b[n:]
		switch num {
		case 1:
			req.Pattern, b, err = consumeWireString(b, typ, "QueryStatsRequest.pattern")
		case 2:
			var v uint64
			v, b, err = consumeWireVarint(b, typ, "QueryStatsRequest.reset")
			if err == nil {
				req.Reset = v != 0
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return xrayQueryStatsRequest{}, err
		}
	}
	return req, nil
}

func encodeQueryStatsResponse(stats []xrayStat) []byte {
	var b []byte
	for _, st := range stats {
		var sb []byte
		if st.Name != "" {
			sb = h2cgrpc.AppendTag(sb, 1, h2cgrpc.WireBytes)
			sb = h2cgrpc.AppendString(sb, st.Name)
		}
		if st.Value != 0 {
			sb = h2cgrpc.AppendTag(sb, 2, h2cgrpc.WireVarint)
			//nolint:gosec // G115: protobuf int64 wire format encodes two's-complement bit pattern as uint64 varint
			sb = h2cgrpc.AppendVarint(sb, uint64(st.Value))
		}
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendBytes(b, sb)
	}
	return b
}

func decodeQueryStatsResponse(b []byte) ([]xrayStat, error) {
	var stats []xrayStat
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return nil, err
		}
		b = b[n:]
		switch num {
		case 1:
			var raw []byte
			raw, b, err = consumeWireBytes(b, typ, "QueryStatsResponse.stat")
			if err == nil {
				var st xrayStat
				st, err = decodeStat(raw)
				if err == nil {
					stats = append(stats, st)
				}
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return nil, err
		}
	}
	return stats, nil
}

func decodeStat(b []byte) (xrayStat, error) {
	var st xrayStat
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return xrayStat{}, err
		}
		b = b[n:]
		switch num {
		case 1:
			st.Name, b, err = consumeWireString(b, typ, "stat.name")
		case 2:
			var v uint64
			v, b, err = consumeWireVarint(b, typ, "stat.value")
			if err == nil {
				//nolint:gosec // G115: protobuf int64 wire format decodes two's-complement uint64 varint back to int64
				st.Value = int64(v)
			}
		default:
			b, err = skipWireField(b, num, typ)
		}
		if err != nil {
			return xrayStat{}, err
		}
	}
	return st, nil
}

func encodeGetStatsRequest(req xrayGetStatsRequest) []byte {
	var b []byte
	if req.Name != "" {
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, req.Name)
	}
	if req.Reset {
		b = h2cgrpc.AppendTag(b, 2, h2cgrpc.WireVarint)
		b = h2cgrpc.AppendVarint(b, 1)
	}
	return b
}

func decodeGetStatsRequest(b []byte) (xrayGetStatsRequest, error) {
	var req xrayGetStatsRequest
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return xrayGetStatsRequest{}, err
		}
		b = b[n:]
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
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, u)
	}
	return b
}

func decodeGetAllOnlineUsersResponse(b []byte) ([]string, error) {
	var users []string
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return nil, err
		}
		b = b[n:]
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
		b = h2cgrpc.AppendTag(b, 1, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendString(b, resp.Name)
	}
	for ip, ts := range resp.IPs {
		var entry []byte
		if ip != "" {
			entry = h2cgrpc.AppendTag(entry, 1, h2cgrpc.WireBytes)
			entry = h2cgrpc.AppendString(entry, ip)
		}
		if ts != 0 {
			entry = h2cgrpc.AppendTag(entry, 2, h2cgrpc.WireVarint)
			//nolint:gosec // G115: protobuf int64 wire format encodes two's-complement bit pattern as uint64 varint
			entry = h2cgrpc.AppendVarint(entry, uint64(ts))
		}
		b = h2cgrpc.AppendTag(b, 2, h2cgrpc.WireBytes)
		b = h2cgrpc.AppendBytes(b, entry)
	}
	return b
}

func decodeGetStatsOnlineIPListResponse(b []byte) (xrayOnlineIPListResponse, error) {
	resp := xrayOnlineIPListResponse{IPs: make(map[string]int64)}
	for len(b) > 0 {
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return xrayOnlineIPListResponse{}, err
		}
		b = b[n:]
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
		num, typ, n, err := h2cgrpc.ConsumeTag(b)
		if err != nil {
			return "", 0, err
		}
		b = b[n:]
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
