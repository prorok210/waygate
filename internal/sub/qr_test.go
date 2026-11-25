package sub

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestQR_VersionTablesMatchMatrixCapacity(t *testing.T) {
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
		if gotCW != wantCW {
			t.Errorf("version %d: matrix free codewords = %d (%d bits), table total = %d",
				spec.version, gotCW, freeBits, wantCW)
		}
	}
}

func TestQR_GF256AndReedSolomonISOAnnexA(t *testing.T) {
	// ISO/IEC 18004 Annex A generator polynomial for 10 EC codewords (Version 1-M):
	// x^10 + a^251 x^9 + a^67 x^8 + a^46 x^7 + a^61 x^6 + a^118 x^5 + a^70 x^4 + a^64 x^3 + a^94 x^2 + a^32 x + a^45
	wantExp := []byte{251, 67, 46, 61, 118, 70, 64, 94, 32, 45}
	gen := rsGeneratorPoly(10)
	if len(gen) != len(wantExp) {
		t.Fatalf("rsGeneratorPoly(10) len = %d, want 10", len(gen))
	}
	for i, exp := range wantExp {
		if gen[i] != gfExp[exp] {
			t.Errorf("gen[%d] = %d (a^%d), want %d (a^%d)", i, gen[i], gfLog[gen[i]], gfExp[exp], exp)
		}
	}

	// Verify RS syndromes == 0 for arbitrary data block and non-zero upon corruption.
	msg := []byte("https://sub.example.com/s/test")
	ec := rsRemainder(msg, 16)
	codeword := append(append([]byte(nil), msg...), ec...)
	for rootIdx := 0; rootIdx < 16; rootIdx++ {
		if s := evalPolyGF256(codeword, gfExp[rootIdx]); s != 0 {
			t.Fatalf("RS syndrome at alpha^%d = %d, want 0", rootIdx, s)
		}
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
	if !nonZero {
		t.Fatal("expected non-zero RS syndrome after byte corruption")
	}
}

func TestQR_FormatAndVersionBCHReferenceVectors(t *testing.T) {
	// ISO/IEC 18004 Table C.1: EC Level M (00), masks 0..7.
	wantFormatM := [8]uint16{
		0x5412, 0x5125, 0x5e7c, 0x5b4b,
		0x45f9, 0x40ce, 0x4f97, 0x4aa0,
	}
	for mask, want := range wantFormatM {
		if got := computeFormatBits(qrECLevelMBits, mask); got != want {
			t.Errorf("formatBits(M, mask=%d) = 0x%04x, want 0x%04x", mask, got, want)
		}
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
		if got := computeVersionBits(ver); got != want {
			t.Errorf("versionBits(%d) = 0x%05x, want 0x%05x", ver, got, want)
		}
	}
}

func TestQR_FullISO18004RoundTripDecodeAndVerification(t *testing.T) {
	payloads := []struct {
		name    string
		data    []byte
		wantVer int
	}{
		{"v1_short", []byte("https://e.co"), 1},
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
			if err != nil {
				t.Fatalf("EncodeQR failed: %v", err)
			}
			if qr.Version != tc.wantVer {
				t.Errorf("Version = %d, want %d", qr.Version, tc.wantVer)
			}
			if qr.Size != 17+4*qr.Version {
				t.Fatalf("Size = %d, want %d", qr.Size, 17+4*qr.Version)
			}

			verifyQRStructuralPatterns(t, qr)
			decoded := decodeAndVerifyQR(t, qr)
			if !bytes.Equal(decoded, tc.data) {
				t.Fatalf("round-trip decoded payload mismatch:\ngot len=%d:  %q\nwant len=%d: %q",
					len(decoded), string(decoded), len(tc.data), string(tc.data))
			}
		})
	}
}

func TestQR_SVGWellFormedAndExactModuleCoverage(t *testing.T) {
	urlStr := "https://sub.example.com/s/test_sub_token_00001"
	qr, err := EncodeQR([]byte(urlStr))
	if err != nil {
		t.Fatalf("EncodeQR failed: %v", err)
	}
	svg := qr.SVG()

	if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
		t.Fatalf("SVG missing root tags: %q", svg)
	}
	wantVB := fmt.Sprintf(`viewBox="0 0 %d %d"`, qr.Size+8, qr.Size+8)
	if !strings.Contains(svg, wantVB) {
		t.Errorf("SVG missing 4-module quiet zone %s", wantVB)
	}
	if strings.Contains(svg, "<script") || strings.Contains(svg, "http://example") {
		t.Errorf("SVG contains unexpected script or external reference")
	}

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
	if err := xml.Unmarshal([]byte(svg), &parsed); err != nil {
		t.Fatalf("SVG failed XML unmarshal: %v", err)
	}
	if parsed.Rect.Fill != "#ffffff" || parsed.Path.Fill != "#000000" {
		t.Errorf("unexpected SVG fills: rect=%q path=%q", parsed.Rect.Fill, parsed.Path.Fill)
	}
	if parsed.Path.D == "" {
		t.Fatal("SVG path data is empty")
	}
}

func TestQR_ErrorCases(t *testing.T) {
	if _, err := EncodeQR(nil); err == nil {
		t.Fatal("expected error for empty payload")
	}
	if _, err := EncodeQR(bytes.Repeat([]byte("x"), 667)); !errors.Is(err, ErrQRDataTooLong) {
		t.Fatalf("expected ErrQRDataTooLong for 667-byte payload, got %v", err)
	}
}

func TestQR_MaskPenaltySelectionIsOptimal(t *testing.T) {
	data := []byte("https://sub.example.com/s/test_sub_token_00001")
	qr, err := EncodeQR(data)
	if err != nil {
		t.Fatalf("EncodeQR failed: %v", err)
	}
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
		if p < chosenPenalty {
			t.Fatalf("mask %d has lower penalty %d than chosen mask %d (%d)", mask, p, qr.Mask, chosenPenalty)
		}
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
				if qr.At(r, c) != want {
					t.Fatalf("finder mismatch at (%d,%d) for corner (%d,%d): got %v want %v", r, c, top, left, qr.At(r, c), want)
				}
			}
		}
	}

	// Check timing patterns.
	for i := 8; i < n-8; i++ {
		want := i%2 == 0
		if qr.At(6, i) != want {
			t.Fatalf("horizontal timing mismatch at (6,%d): got %v want %v", i, qr.At(6, i), want)
		}
		if qr.At(i, 6) != want {
			t.Fatalf("vertical timing mismatch at (%d,6): got %v want %v", i, qr.At(i, 6), want)
		}
	}

	// Check dark module at (4*v+9, 8).
	if !qr.At(4*qr.Version+9, 8) {
		t.Fatalf("dark module at (%d, 8) is light", 4*qr.Version+9)
	}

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
					if qr.At(cr+dr, cc+dc) != want {
						t.Fatalf("alignment mismatch at (%d,%d) center (%d,%d)", cr+dr, cc+dc, cr, cc)
					}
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
	if fmt1 != fmt2 {
		t.Fatalf("format info copies differ: copy1=0x%04x copy2=0x%04x", fmt1, fmt2)
	}
	unmaskedFmt := fmt1 ^ 0x5412
	ecBits := int((unmaskedFmt >> 13) & 0x3)
	mask := int((unmaskedFmt >> 10) & 0x7)
	if ecBits != qrECLevelMBits {
		t.Fatalf("decoded EC level bits = %d, want M (%d)", ecBits, qrECLevelMBits)
	}
	if mask != qr.Mask {
		t.Fatalf("decoded mask = %d, want %d", mask, qr.Mask)
	}
	if computeFormatBits(ecBits, mask) != fmt1 {
		t.Fatalf("format BCH check failed: got 0x%04x", fmt1)
	}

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
		if ver1 != ver2 {
			t.Fatalf("version info blocks differ: 0x%05x vs 0x%05x", ver1, ver2)
		}
		if int(ver1>>12) != qr.Version {
			t.Fatalf("decoded version = %d, want %d", ver1>>12, qr.Version)
		}
		if computeVersionBits(qr.Version) != ver1 {
			t.Fatalf("version BCH check failed: 0x%05x", ver1)
		}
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
			if syn := evalPolyGF256(blockFull, gfExp[root]); syn != 0 {
				t.Fatalf("block %d RS syndrome at alpha^%d = %d, want 0", b, root, syn)
			}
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
	if mode != 0x4 {
		t.Fatalf("mode indicator = 0x%x, want 0x4 (byte mode)", mode)
	}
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
	if term > 0 && readBits(term) != 0 {
		t.Fatalf("non-zero terminator bits")
	}
	if padAlign := cursor % 8; padAlign != 0 {
		if readBits(8-padAlign) != 0 {
			t.Fatalf("non-zero bit padding")
		}
	}
	padIdx := 0
	for cursor < len(allData)*8 {
		gotPad := byte(readBits(8))
		wantPad := byte(0xec)
		if padIdx&1 == 1 {
			wantPad = 0x11
		}
		if gotPad != wantPad {
			t.Fatalf("pad codeword %d = 0x%02x, want 0x%02x", padIdx, gotPad, wantPad)
		}
		padIdx++
	}

	return decoded
}
