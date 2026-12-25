package sub

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQR_VersionTablesMatchMatrixCapacity(t *testing.T) {
	t.Parallel()
	for _, spec := range qrVersionsM {
		size := 17 + 4*spec.version
		modules := make([]bool, size*size)
		isFunc := make([]bool, size*size)
		placeFunctionPatterns(modules, isFunc, size, spec)

		freeBits := 0
		for _, f := range isFunc {
			if !f {
				freeBits++
			}
		}
		gotCW := freeBits / 8
		wantCW := spec.totalDataCW() + spec.totalBlocks()*spec.ecPerBlock
		assert.Equalf(t, wantCW, gotCW, "version %d matrix free codewords (%d bits)", spec.version, freeBits)
	}
}

func TestQR_GF256AndReedSolomonISOAnnexA(t *testing.T) {
	t.Parallel()
	// ISO/IEC 18004 Annex A generator polynomial for 10 EC codewords (Version 1-M):
	// x^10 + a^251 x^9 + a^67 x^8 + a^46 x^7 + a^61 x^6 + a^118 x^5 + a^70 x^4 + a^64 x^3 + a^94 x^2 + a^32 x + a^45
	wantExp := []byte{251, 67, 46, 61, 118, 70, 64, 94, 32, 45}
	gen := rsGeneratorPoly(10)
	require.Len(t, gen, len(wantExp))
	for i, exp := range wantExp {
		assert.Equalf(t, gfExp[exp], gen[i], "gen[%d] (a^%d vs a^%d)", i, gfLog[gen[i]], exp)
	}

	// Verify RS syndromes == 0 for arbitrary data block and non-zero upon corruption.
	msg := []byte("https://sub.example.com/s/test")
	ec := rsRemainder(msg, 16)
	codeword := append(append([]byte(nil), msg...), ec...)
	for rootIdx := 0; rootIdx < 16; rootIdx++ {
		assert.Zerof(t, evalPolyGF256(codeword, gfExp[rootIdx]), "RS syndrome at alpha^%d", rootIdx)
	}

	// Corrupt one byte and verify at least one syndrome becomes non-zero.
	codeword[3] ^= 0x5a
	nonZero := false
	for rootIdx := 0; rootIdx < 16; rootIdx++ {
		if evalPolyGF256(codeword, gfExp[rootIdx]) != 0 {
			nonZero = true
			break
		}
	}
	assert.True(t, nonZero, "expected non-zero RS syndrome after byte corruption")
}

func TestQR_FormatAndVersionBCHReferenceVectors(t *testing.T) {
	t.Parallel()
	// ISO/IEC 18004 Table C.1: EC Level M (00), masks 0..7.
	wantFormatM := [8]uint16{
		0x5412, 0x5125, 0x5e7c, 0x5b4b,
		0x45f9, 0x40ce, 0x4f97, 0x4aa0,
	}
	for mask, want := range wantFormatM {
		assert.Equalf(t, want, computeFormatBits(qrECLevelMBits, mask), "formatBits(M, mask=%d)", mask)
	}

	// ISO/IEC 18004 Table D.1: Version Information BCH(18,6) vectors.
	wantVersions := map[int]uint32{
		7:  0x07c94,
		8:  0x085bc,
		10: 0x0a4d3,
		15: 0x0f928,
		20: 0x149a6,
	}
	for ver, want := range wantVersions {
		assert.Equalf(t, want, computeVersionBits(ver), "versionBits(%d)", ver)
	}
}

func TestQR_FullISO18004RoundTripDecodeAndVerification(t *testing.T) {
	t.Parallel()
	payloads := []struct {
		name    string
		data    []byte
		wantVer int
	}{
		{"v1_short", []byte("example.com"), 1},
		{"v1_max_14", bytes.Repeat([]byte("a"), 14), 1},
		{"v2_min_15", bytes.Repeat([]byte("b"), 15), 2},
		{"v2_max_26", bytes.Repeat([]byte("c"), 26), 2},
		{"v3_url", []byte("https://sub.example.com/s/test_token"), 3},
		{"v4_sub_url", []byte("https://sub.example.com/sub-prefix/test_sub_token_00001"), 4},
		{"v5_utf8", []byte("https://sub.example.com/s/test_sub_token_00001?label=Waygate-%D0%9F%D1%80%D0%B8"), 5},
		{"v7_with_version_info", bytes.Repeat([]byte("7"), 122), 7},
		{"v8_two_groups", bytes.Repeat([]byte("8"), 152), 8},
		{"v10_16bit_count", bytes.Repeat([]byte("X"), 213), 10},
		{"v14_four_align_coords", bytes.Repeat([]byte("Y"), 362), 14},
		{"v20_max_capacity_666", bytes.Repeat([]byte("Z"), 666), 20},
	}

	for _, tc := range payloads {
		t.Run(tc.name, func(t *testing.T) {
			qr, err := EncodeQR(tc.data)
			require.NoError(t, err, "EncodeQR")
			assert.Equal(t, tc.wantVer, qr.Version)
			require.Equal(t, 17+4*qr.Version, qr.Size)

			verifyQRStructuralPatterns(t, qr)
			decoded := decodeAndVerifyQR(t, qr)
			assert.Equal(t, tc.data, decoded, "round-trip decoded payload mismatch")
		})
	}
}

func TestQR_SVGWellFormedAndExactModuleCoverage(t *testing.T) {
	t.Parallel()
	urlStr := "https://sub.example.com/s/test_sub_token_00001"
	qr, err := EncodeQR([]byte(urlStr))
	require.NoError(t, err, "EncodeQR")
	svg := qr.SVG()

	require.Truef(t, strings.HasPrefix(svg, "<svg "), "SVG missing root opening tag: %q", svg)
	require.Truef(t, strings.HasSuffix(svg, "</svg>"), "SVG missing root closing tag: %q", svg)
	wantVB := fmt.Sprintf(`viewBox="0 0 %d %d"`, qr.Size+8, qr.Size+8)
	assert.Contains(t, svg, wantVB, "SVG missing 4-module quiet zone")
	assert.NotContains(t, svg, "<script")
	assert.NotContains(t, svg, "http://example")

	// Verify SVG parses cleanly as XML.
	var parsed struct {
		XMLName xml.Name `xml:"svg"`
		ViewBox string   `xml:"viewBox,attr"`
		Rect    struct {
			Fill string `xml:"fill,attr"`
		} `xml:"rect"`
		Path struct {
			Fill string `xml:"fill,attr"`
			D    string `xml:"d,attr"`
		} `xml:"path"`
	}
	require.NoError(t, xml.Unmarshal([]byte(svg), &parsed), "SVG XML unmarshal")
	assert.Equal(t, "#ffffff", parsed.Rect.Fill)
	assert.Equal(t, "#000000", parsed.Path.Fill)
	require.NotEmpty(t, parsed.Path.D, "SVG path data is empty")
}

func TestQR_ErrorCases(t *testing.T) {
	t.Parallel()
	_, err := EncodeQR(nil)
	require.Error(t, err, "expected error for empty payload")
	_, err = EncodeQR(bytes.Repeat([]byte("x"), 667))
	require.ErrorIs(t, err, ErrQRDataTooLong, "667-byte payload")
}

func TestQR_MaskPenaltySelectionIsOptimal(t *testing.T) {
	t.Parallel()
	data := []byte("https://sub.example.com/s/test_sub_token_00001")
	qr, err := EncodeQR(data)
	require.NoError(t, err, "EncodeQR")
	chosenPenalty := evaluateMaskPenalty(qr.modules, qr.Size)

	// Recompute all 8 masks independently and assert chosen mask has minimum penalty.
	spec := qrVersionsM[qr.Version-1]
	dataCW := encodeByteModeData(data, spec)
	finalCW := interleaveCodewords(dataCW, spec)
	base := make([]bool, qr.Size*qr.Size)
	isFunc := make([]bool, qr.Size*qr.Size)
	placeFunctionPatterns(base, isFunc, qr.Size, spec)
	placeCodewords(base, isFunc, qr.Size, finalCW)

	for mask := 0; mask < 8; mask++ {
		cand := append([]bool(nil), base...)
		applyMask(cand, isFunc, qr.Size, mask)
		writeFormatBits(cand, qr.Size, qrECLevelMBits, mask)
		p := evaluateMaskPenalty(cand, qr.Size)
		assert.GreaterOrEqualf(t, p, chosenPenalty, "mask %d has lower penalty than chosen mask %d", mask, qr.Mask)
	}
}

func evalPolyGF256(coeffs []byte, x byte) byte {
	var acc byte
	for _, c := range coeffs {
		acc = gfMul(acc, x) ^ c
	}
	return acc
}

func verifyQRStructuralPatterns(t *testing.T, qr *QRCode) {
	t.Helper()
	n := qr.Size

	// Check 3 finder patterns (7x7) and 1-module white separators.
	corners := [][2]int{{0, 0}, {0, n - 7}, {n - 7, 0}}
	for _, corner := range corners {
		top, left := corner[0], corner[1]
		for dr := -1; dr <= 7; dr++ {
			for dc := -1; dc <= 7; dc++ {
				r, c := top+dr, left+dc
				if r < 0 || c < 0 || r >= n || c >= n {
					continue
				}
				inOuter := dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6
				onBorder := dr == 0 || dr == 6 || dc == 0 || dc == 6
				inCenter := dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4
				want := inOuter && (onBorder || inCenter)
				require.Equalf(t, want, qr.At(r, c), "finder mismatch at (%d,%d) for corner (%d,%d)", r, c, top, left)
			}
		}
	}

	// Check timing patterns.
	for i := 8; i < n-8; i++ {
		want := i%2 == 0
		require.Equalf(t, want, qr.At(6, i), "horizontal timing mismatch at (6,%d)", i)
		require.Equalf(t, want, qr.At(i, 6), "vertical timing mismatch at (%d,6)", i)
	}

	// Check dark module at (4*v+9, 8).
	require.Truef(t, qr.At(4*qr.Version+9, 8), "dark module at (%d, 8) is light", 4*qr.Version+9)

	// Check alignment patterns.
	spec := qrVersionsM[qr.Version-1]
	for _, cr := range spec.alignCenters {
		for _, cc := range spec.alignCenters {
			if (cr <= 8 && cc <= 8) || (cr <= 8 && cc >= n-9) || (cr >= n-9 && cc <= 8) {
				continue
			}
			for dr := -2; dr <= 2; dr++ {
				for dc := -2; dc <= 2; dc++ {
					ar, ac := dr, dc
					if ar < 0 {
						ar = -ar
					}
					if ac < 0 {
						ac = -ac
					}
					d := ar
					if ac > d {
						d = ac
					}
					want := d == 0 || d == 2
					require.Equalf(t, want, qr.At(cr+dr, cc+dc), "alignment mismatch at (%d,%d) center (%d,%d)", cr+dr, cc+dc, cr, cc)
				}
			}
		}
	}
}

func decodeAndVerifyQR(t *testing.T, qr *QRCode) []byte {
	t.Helper()
	n := qr.Size

	// Read both copies of 15-bit format info.
	readBit := func(r, c int) uint16 {
		if qr.At(r, c) {
			return 1
		}
		return 0
	}
	copy1Coords := [15][2]int{
		{8, 0}, {8, 1}, {8, 2}, {8, 3}, {8, 4}, {8, 5}, {8, 7},
		{8, 8}, {7, 8}, {5, 8}, {4, 8}, {3, 8}, {2, 8}, {1, 8}, {0, 8},
	}
	var fmt1 uint16
	for i, rc := range copy1Coords {
		fmt1 |= readBit(rc[0], rc[1]) << uint(14-i)
	}
	var fmt2 uint16
	for i := 0; i < 7; i++ {
		fmt2 |= readBit(n-1-i, 8) << uint(14-i)
	}
	for i := 0; i < 8; i++ {
		fmt2 |= readBit(8, n-8+i) << uint(7-i)
	}
	require.Equalf(t, fmt1, fmt2, "format info copies differ: copy1=0x%04x copy2=0x%04x", fmt1, fmt2)
	unmaskedFmt := fmt1 ^ 0x5412
	ecBits := int((unmaskedFmt >> 13) & 0x3)
	mask := int((unmaskedFmt >> 10) & 0x7)
	require.Equal(t, qrECLevelMBits, ecBits, "decoded EC level bits")
	require.Equal(t, qr.Mask, mask, "decoded mask")
	require.Equalf(t, fmt1, computeFormatBits(ecBits, mask), "format BCH check failed: 0x%04x", fmt1)

	// For Version >= 7, verify both 18-bit version info blocks.
	if qr.Version >= 7 {
		var ver1, ver2 uint32
		for i := 0; i < 18; i++ {
			a := n - 11 + (i % 3)
			b := i / 3
			if qr.At(a, b) {
				ver1 |= 1 << uint(i)
			}
			if qr.At(b, a) {
				ver2 |= 1 << uint(i)
			}
		}
		require.Equalf(t, ver1, ver2, "version info blocks differ: 0x%05x vs 0x%05x", ver1, ver2)
		require.Equal(t, qr.Version, int(ver1>>12), "decoded version")
		require.Equalf(t, ver1, computeVersionBits(qr.Version), "version BCH check failed: 0x%05x", ver1)
	}

	// Build function mask and read zig-zag unmasked bits.
	spec := qrVersionsM[qr.Version-1]
	dummy := make([]bool, n*n)
	isFunc := make([]bool, n*n)
	placeFunctionPatterns(dummy, isFunc, n, spec)

	totalCW := spec.totalDataCW() + spec.totalBlocks()*spec.ecPerBlock
	rawCW := make([]byte, totalCW)
	bitIdx := 0
	upward := true

	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := 0; step < n; step++ {
			r := step
			if upward {
				r = n - 1 - step
			}
			for dx := 0; dx < 2; dx++ {
				c := right - dx
				if isFunc[r*n+c] {
					continue
				}
				if bitIdx < totalCW*8 {
					bit := qr.At(r, c)
					if maskCondition(mask, r, c) {
						bit = !bit
					}
					if bit {
						rawCW[bitIdx/8] |= 1 << uint(7-(bitIdx%8))
					}
					bitIdx++
				}
			}
		}
		upward = !upward
	}

	// De-interleave blocks and verify Reed-Solomon syndromes == 0 for every block.
	numBlocks := spec.totalBlocks()
	dataBlocks := make([][]byte, numBlocks)
	for i := 0; i < spec.g1Blocks; i++ {
		dataBlocks[i] = make([]byte, spec.g1DataCW)
	}
	for i := 0; i < spec.g2Blocks; i++ {
		dataBlocks[spec.g1Blocks+i] = make([]byte, spec.g2DataCW)
	}
	ecBlocks := make([][]byte, numBlocks)
	for i := range ecBlocks {
		ecBlocks[i] = make([]byte, spec.ecPerBlock)
	}

	pos := 0
	maxDataLen := spec.g1DataCW
	if spec.g2Blocks > 0 && spec.g2DataCW > maxDataLen {
		maxDataLen = spec.g2DataCW
	}
	for i := 0; i < maxDataLen; i++ {
		for b := 0; b < numBlocks; b++ {
			if i < len(dataBlocks[b]) {
				dataBlocks[b][i] = rawCW[pos]
				pos++
			}
		}
	}
	for i := 0; i < spec.ecPerBlock; i++ {
		for b := 0; b < numBlocks; b++ {
			ecBlocks[b][i] = rawCW[pos]
			pos++
		}
	}

	var allData []byte
	for b := 0; b < numBlocks; b++ {
		blockFull := append(append([]byte(nil), dataBlocks[b]...), ecBlocks[b]...)
		for root := 0; root < spec.ecPerBlock; root++ {
			require.Zerof(t, evalPolyGF256(blockFull, gfExp[root]), "block %d RS syndrome at alpha^%d", b, root)
		}
		allData = append(allData, dataBlocks[b]...)
	}

	// Parse Byte Mode bit stream.
	cursor := 0
	readBits := func(count int) uint32 {
		var v uint32
		for i := 0; i < count; i++ {
			b := allData[cursor/8]
			bit := (b >> uint(7-(cursor%8))) & 1
			v = (v << 1) | uint32(bit)
			cursor++
		}
		return v
	}

	mode := readBits(4)
	require.Equal(t, uint32(0x4), mode, "mode indicator (byte mode)")
	length := int(readBits(spec.charCountBits()))
	decoded := make([]byte, length)
	for i := 0; i < length; i++ {
		decoded[i] = byte(readBits(8))
	}

	// Verify terminator zero bits and alternating 0xEC/0x11 pad codewords.
	remBits := len(allData)*8 - cursor
	term := remBits
	if term > 4 {
		term = 4
	}
	if term > 0 {
		require.Zero(t, readBits(term), "non-zero terminator bits")
	}
	if padAlign := cursor % 8; padAlign != 0 {
		require.Zero(t, readBits(8-padAlign), "non-zero bit padding")
	}
	padIdx := 0
	for cursor < len(allData)*8 {
		gotPad := byte(readBits(8))
		wantPad := byte(0xec)
		if padIdx&1 == 1 {
			wantPad = 0x11
		}
		require.Equalf(t, wantPad, gotPad, "pad codeword %d", padIdx)
		padIdx++
	}

	return decoded
}
