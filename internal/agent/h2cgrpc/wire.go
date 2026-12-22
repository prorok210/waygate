package h2cgrpc

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// WireType represents a protobuf wire format type.
type WireType int8

const (
	WireVarint     WireType = 0
	WireFixed64    WireType = 1
	WireBytes      WireType = 2
	WireStartGroup WireType = 3
	WireEndGroup   WireType = 4
	WireFixed32    WireType = 5

	maxFieldNumber  = (1 << 29) - 1
	maxGroupNesting = 32
	maxVarintLen64  = binary.MaxVarintLen64
)

var (
	errTruncated       = errors.New("h2cgrpc: truncated protobuf wire payload")
	errVarintOverflow  = errors.New("h2cgrpc: protobuf varint overflow")
	errInvalidTag      = errors.New("h2cgrpc: invalid protobuf field tag")
	errInvalidWireType = errors.New("h2cgrpc: invalid protobuf wire type")
	errGroupDepth      = errors.New("h2cgrpc: protobuf group nesting limit exceeded")
	errUnmatchedGroup  = errors.New("h2cgrpc: unmatched protobuf end-group tag")
)

// AppendTag appends a protobuf field tag (fieldNum << 3 | wireType) to b.
func AppendTag(b []byte, fieldNum int32, typ WireType) []byte {
	//nolint:gosec // G115: callers pass valid positive field numbers and WireType 0..5
	return binary.AppendUvarint(b, uint64(fieldNum)<<3|uint64(typ))
}

// AppendVarint appends a uint64 varint to b.
func AppendVarint(b []byte, v uint64) []byte {
	return binary.AppendUvarint(b, v)
}

// AppendBytes appends a length-delimited byte slice to b.
func AppendBytes(b, v []byte) []byte {
	b = binary.AppendUvarint(b, uint64(len(v)))
	return append(b, v...)
}

// AppendString appends a length-delimited string to b.
func AppendString(b []byte, s string) []byte {
	b = binary.AppendUvarint(b, uint64(len(s)))
	return append(b, s...)
}

// ConsumeVarint parses a uint64 varint from the front of b.
func ConsumeVarint(b []byte) (uint64, int, error) {
	v, n := binary.Uvarint(b)
	if n == 0 {
		return 0, 0, errTruncated
	}
	if n < 0 {
		return 0, 0, errVarintOverflow
	}
	return v, n, nil
}

// ConsumeTag parses a protobuf field tag (field number and wire type) from b.
func ConsumeTag(b []byte) (int32, WireType, int, error) {
	v, n, err := ConsumeVarint(b)
	if err != nil {
		return 0, 0, 0, err
	}
	num := v >> 3
	if num == 0 || num > maxFieldNumber {
		return 0, 0, 0, fmt.Errorf("%w: field %d", errInvalidTag, num)
	}
	typ := WireType(v & 0x7)
	if typ > WireFixed32 {
		return 0, 0, 0, fmt.Errorf("%w: %d", errInvalidWireType, typ)
	}
	//nolint:gosec // G115: num is strictly bounded to 1..maxFieldNumber (fits int32)
	return int32(num), typ, n, nil
}

// ConsumeBytes parses a length-delimited byte slice from b.
func ConsumeBytes(b []byte) ([]byte, int, error) {
	m, n, err := ConsumeVarint(b)
	if err != nil {
		return nil, 0, err
	}
	rem := b[n:]
	if m > uint64(len(rem)) {
		return nil, 0, errTruncated
	}
	//nolint:gosec // G115: m <= uint64(len(rem)) <= math.MaxInt
	length := int(m)
	return rem[:length], n + length, nil
}

// ConsumeString parses a length-delimited string from b.
func ConsumeString(b []byte) (string, int, error) {
	raw, n, err := ConsumeBytes(b)
	if err != nil {
		return "", 0, err
	}
	return string(raw), n, nil
}

// SkipFieldValue advances past a single unknown protobuf field value of the given wire type.
func SkipFieldValue(b []byte, fieldNum int32, typ WireType) (int, error) {
	return skipFieldValueDepth(b, fieldNum, typ, 0)
}

func skipFieldValueDepth(b []byte, fieldNum int32, typ WireType, depth int) (int, error) {
	switch typ {
	case WireVarint:
		_, n, err := ConsumeVarint(b)
		return n, err
	case WireFixed64:
		if len(b) < 8 {
			return 0, errTruncated
		}
		return 8, nil
	case WireBytes:
		_, n, err := ConsumeBytes(b)
		return n, err
	case WireFixed32:
		if len(b) < 4 {
			return 0, errTruncated
		}
		return 4, nil
	case WireStartGroup:
		return skipGroupDepth(b, fieldNum, depth+1)
	case WireEndGroup:
		return 0, errUnmatchedGroup
	default:
		return 0, fmt.Errorf("%w: %d", errInvalidWireType, typ)
	}
}

func skipGroupDepth(b []byte, startFieldNum int32, depth int) (int, error) {
	if depth > maxGroupNesting {
		return 0, errGroupDepth
	}
	consumed := 0
	for len(b) > 0 {
		num, typ, n, err := ConsumeTag(b)
		if err != nil {
			return 0, err
		}
		consumed += n
		b = b[n:]
		if typ == WireEndGroup {
			if num != startFieldNum {
				return 0, errUnmatchedGroup
			}
			return consumed, nil
		}
		m, err := skipFieldValueDepth(b, num, typ, depth)
		if err != nil {
			return 0, err
		}
		consumed += m
		b = b[m:]
	}
	return 0, errTruncated
}
