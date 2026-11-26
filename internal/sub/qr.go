package sub

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrQRDataTooLong indicates the input exceeds the maximum capacity of the QR encoder.
var ErrQRDataTooLong = errors.New("qr payload exceeds maximum supported capacity")

// QRCode represents a finalized ISO/IEC 18004 QR code matrix (Error Correction Level M).
type QRCode struct {
	Version int
	Size    int
	Mask    int
	modules []bool
}

// At reports whether the module at (row, col) is dark.
// Coordinates outside [0, Size) return false (light).
func (q *QRCode) At(row, col int) bool {
	if q == nil || row < 0 || col < 0 || row >= q.Size || col >= q.Size {
		return false
	}
	return q.modules[row*q.Size+col]
}

type qrVersionSpec struct {
	version      int
	ecPerBlock   int
	g1Blocks     int
	g1DataCW     int
	g2Blocks     int
	g2DataCW     int
	alignCenters []int
}

func (s qrVersionSpec) totalDataCW() int {
	return s.g1Blocks*s.g1DataCW + s.g2Blocks*s.g2DataCW
}

func (s qrVersionSpec) totalBlocks() int {
	return s.g1Blocks + s.g2Blocks
}

func (s qrVersionSpec) charCountBits() int {
	if s.version <= 9 {
		return 8
	}
	return 16
}

func (s qrVersionSpec) maxBytePayload() int {
	// 4-bit byte mode indicator + 8- or 16-bit character count indicator.
	overheadBits := 4 + s.charCountBits()
	return (s.totalDataCW()*8 - overheadBits) / 8
}

// ISO/IEC 18004 Table 9 (Error Correction Level M) and Annex E Table E.1 (Versions 1..20).
// Supports UTF-8 byte payloads up to 666 bytes.
var qrVersionsM = []qrVersionSpec{
	{version: 1, ecPerBlock: 10, g1Blocks: 1, g1DataCW: 16, g2Blocks: 0, g2DataCW: 0, alignCenters: nil},
	{version: 2, ecPerBlock: 16, g1Blocks: 1, g1DataCW: 28, g2Blocks: 0, g2DataCW: 0, alignCenters: []int{6, 18}},
	{version: 3, ecPerBlock: 26, g1Blocks: 1, g1DataCW: 44, g2Blocks: 0, g2DataCW: 0, alignCenters: []int{6, 22}},
	{version: 4, ecPerBlock: 18, g1Blocks: 2, g1DataCW: 32, g2Blocks: 0, g2DataCW: 0, alignCenters: []int{6, 26}},
	{version: 5, ecPerBlock: 24, g1Blocks: 2, g1DataCW: 43, g2Blocks: 0, g2DataCW: 0, alignCenters: []int{6, 30}},
	{version: 6, ecPerBlock: 16, g1Blocks: 4, g1DataCW: 27, g2Blocks: 0, g2DataCW: 0, alignCenters: []int{6, 34}},
	{version: 7, ecPerBlock: 18, g1Blocks: 4, g1DataCW: 31, g2Blocks: 0, g2DataCW: 0, alignCenters: []int{6, 22, 38}},
	{version: 8, ecPerBlock: 22, g1Blocks: 2, g1DataCW: 38, g2Blocks: 2, g2DataCW: 39, alignCenters: []int{6, 24, 42}},
	{version: 9, ecPerBlock: 22, g1Blocks: 3, g1DataCW: 36, g2Blocks: 2, g2DataCW: 37, alignCenters: []int{6, 26, 46}},
	{version: 10, ecPerBlock: 26, g1Blocks: 4, g1DataCW: 43, g2Blocks: 1, g2DataCW: 44, alignCenters: []int{6, 28, 50}},
	{version: 11, ecPerBlock: 30, g1Blocks: 1, g1DataCW: 50, g2Blocks: 4, g2DataCW: 51, alignCenters: []int{6, 30, 54}},
	{version: 12, ecPerBlock: 22, g1Blocks: 6, g1DataCW: 36, g2Blocks: 2, g2DataCW: 37, alignCenters: []int{6, 32, 58}},
	{version: 13, ecPerBlock: 22, g1Blocks: 8, g1DataCW: 37, g2Blocks: 1, g2DataCW: 38, alignCenters: []int{6, 34, 62}},
	{version: 14, ecPerBlock: 24, g1Blocks: 4, g1DataCW: 40, g2Blocks: 5, g2DataCW: 41, alignCenters: []int{6, 26, 46, 66}},
	{version: 15, ecPerBlock: 24, g1Blocks: 5, g1DataCW: 41, g2Blocks: 5, g2DataCW: 42, alignCenters: []int{6, 26, 48, 70}},
	{version: 16, ecPerBlock: 28, g1Blocks: 7, g1DataCW: 45, g2Blocks: 3, g2DataCW: 46, alignCenters: []int{6, 26, 50, 74}},
	{version: 17, ecPerBlock: 28, g1Blocks: 10, g1DataCW: 46, g2Blocks: 1, g2DataCW: 47, alignCenters: []int{6, 30, 54, 78}},
	{version: 18, ecPerBlock: 26, g1Blocks: 9, g1DataCW: 43, g2Blocks: 4, g2DataCW: 44, alignCenters: []int{6, 30, 56, 82}},
	{version: 19, ecPerBlock: 26, g1Blocks: 3, g1DataCW: 44, g2Blocks: 11, g2DataCW: 45, alignCenters: []int{6, 30, 58, 86}},
	{version: 20, ecPerBlock: 26, g1Blocks: 3, g1DataCW: 41, g2Blocks: 13, g2DataCW: 42, alignCenters: []int{6, 34, 62, 90}},
}

// GF(256) lookup tables with primitive polynomial x^8 + x^4 + x^3 + x^2 + 1 (0x11D).
var (
	gfExp [512]byte
	gfLog [256]byte
)

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfExp[i+255] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11d
		}
	}
	gfExp[510] = gfExp[0]
	gfExp[511] = gfExp[1]
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

// rsGeneratorPoly returns the Reed-Solomon generator polynomial coefficients
// for ecLen error correction codewords, omitting the leading monic 1 coefficient.
func rsGeneratorPoly(ecLen int) []byte {
	poly := []byte{1}
	for i := 0; i < ecLen; i++ {
		root := gfExp[i]
		next := make([]byte, len(poly)+1)
		for j := 0; j < len(poly); j++ {
			next[j] ^= poly[j]
			next[j+1] ^= gfMul(poly[j], root)
		}
		poly = next
	}
	return poly[1:]
}

func rsRemainder(data []byte, ecLen int) []byte {
	gen := rsGeneratorPoly(ecLen)
	rem := make([]byte, ecLen)
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[ecLen-1] = 0
		if factor != 0 {
			for i := 0; i < ecLen; i++ {
				rem[i] ^= gfMul(gen[i], factor)
			}
		}
	}
	return rem
}

// EncodeQR encodes raw bytes into an ISO/IEC 18004 QR code (Byte mode, EC Level M).
func EncodeQR(data []byte) (*QRCode, error) {
	if len(data) == 0 {
		return nil, errors.New("qr payload is empty")
	}

	spec, ok := selectQRVersion(len(data))
	if !ok {
		return nil, fmt.Errorf("%w: %d bytes", ErrQRDataTooLong, len(data))
	}

	dataCodewords := encodeByteModeData(data, spec)
	finalCodewords := interleaveCodewords(dataCodewords, spec)

	size := 17 + 4*spec.version
	base := make([]bool, size*size)
	isFunc := make([]bool, size*size)

	placeFunctionPatterns(base, isFunc, size, spec)
	placeCodewords(base, isFunc, size, finalCodewords)

	bestMask := 0
	bestPenalty := -1
	var bestModules []bool

	for mask := 0; mask < 8; mask++ {
		candidate := make([]bool, len(base))
		copy(candidate, base)
		applyMask(candidate, isFunc, size, mask)
		writeFormatBits(candidate, size, qrECLevelMBits, mask)

		penalty := evaluateMaskPenalty(candidate, size)
		if bestPenalty < 0 || penalty < bestPenalty {
			bestPenalty = penalty
			bestMask = mask
			bestModules = candidate
		}
	}

	return &QRCode{
		Version: spec.version,
		Size:    size,
		Mask:    bestMask,
		modules: bestModules,
	}, nil
}

// RenderQRSVG encodes content into a QR code and renders it as a self-contained inline SVG.
func RenderQRSVG(content string) (string, error) {
	qr, err := EncodeQR([]byte(content))
	if err != nil {
		return "", err
	}
	return qr.SVG(), nil
}

// SVG renders the QR code as a compact, crisp inline SVG with a 4-module ISO quiet zone.
func (q *QRCode) SVG() string {
	const quietZone = 4
	vbSize := q.Size + 2*quietZone

	var path strings.Builder
	path.Grow(q.Size * q.Size * 3)

	for r := 0; r < q.Size; r++ {
		c := 0
		for c < q.Size {
			if !q.At(r, c) {
				c++
				continue
			}
			runStart := c
			for c < q.Size && q.At(r, c) {
				c++
			}
			runLen := c - runStart
			path.WriteByte('M')
			path.WriteString(strconv.Itoa(runStart + quietZone))
			path.WriteByte(' ')
			path.WriteString(strconv.Itoa(r + quietZone))
			path.WriteByte('h')
			path.WriteString(strconv.Itoa(runLen))
			path.WriteString("v1h-")
			path.WriteString(strconv.Itoa(runLen))
			path.WriteByte('z')
		}
	}

	vb := strconv.Itoa(vbSize)
	var b strings.Builder
	b.Grow(path.Len() + 256)
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `)
	b.WriteString(vb)
	b.WriteByte(' ')
	b.WriteString(vb)
	b.WriteString(`" width="240" height="240" shape-rendering="crispEdges" role="img" aria-label="Subscription QR code">`)
	b.WriteString(`<rect width="100%" height="100%" fill="#ffffff"/>`)
	b.WriteString(`<path fill="#000000" d="`)
	b.WriteString(path.String())
	b.WriteString(`"/></svg>`)
	return b.String()
}

func selectQRVersion(payloadLen int) (qrVersionSpec, bool) {
	for _, spec := range qrVersionsM {
		if payloadLen <= spec.maxBytePayload() {
			return spec, true
		}
	}
	return qrVersionSpec{}, false
}

type bitBuffer struct {
	bytes []byte
	nbits int
}

func (bb *bitBuffer) appendBits(val uint32, count int) {
	for i := count - 1; i >= 0; i-- {
		bit := byte((val >> uint(i)) & 1)
		if bb.nbits%8 == 0 {
			bb.bytes = append(bb.bytes, 0)
		}
		if bit != 0 {
			bb.bytes[bb.nbits/8] |= 1 << uint(7-(bb.nbits%8))
		}
		bb.nbits++
	}
}

func encodeByteModeData(data []byte, spec qrVersionSpec) []byte {
	totalDataCW := spec.totalDataCW()
	totalDataBits := totalDataCW * 8

	bb := bitBuffer{bytes: make([]byte, 0, totalDataCW)}
	// Byte mode indicator: 0100.
	bb.appendBits(0x4, 4)
	// Character count indicator (8 bits for v1..9, 16 bits for v10..20).
	//nolint:gosec // G115: len(data) is bounded by selectQRVersion to maxBytePayload (<= 666).
	bb.appendBits(uint32(len(data)), spec.charCountBits())
	for _, b := range data {
		bb.appendBits(uint32(b), 8)
	}

	// Terminator: up to 4 zero bits.
	termBits := totalDataBits - bb.nbits
	if termBits > 4 {
		termBits = 4
	}
	if termBits > 0 {
		bb.appendBits(0, termBits)
	}

	// Pad to next byte boundary.
	if rem := bb.nbits % 8; rem != 0 {
		bb.appendBits(0, 8-rem)
	}

	// Pad codewords alternating 0xEC and 0x11.
	padBytes := [2]byte{0xec, 0x11}
	for i := 0; len(bb.bytes) < totalDataCW; i++ {
		bb.bytes = append(bb.bytes, padBytes[i&1])
	}
	return bb.bytes
}

func interleaveCodewords(dataCW []byte, spec qrVersionSpec) []byte {
	numBlocks := spec.totalBlocks()
	dataBlocks := make([][]byte, 0, numBlocks)
	ecBlocks := make([][]byte, 0, numBlocks)

	offset := 0
	for i := 0; i < spec.g1Blocks; i++ {
		blk := dataCW[offset : offset+spec.g1DataCW]
		offset += spec.g1DataCW
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsRemainder(blk, spec.ecPerBlock))
	}
	for i := 0; i < spec.g2Blocks; i++ {
		blk := dataCW[offset : offset+spec.g2DataCW]
		offset += spec.g2DataCW
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsRemainder(blk, spec.ecPerBlock))
	}

	maxDataLen := spec.g1DataCW
	if spec.g2Blocks > 0 && spec.g2DataCW > maxDataLen {
		maxDataLen = spec.g2DataCW
	}

	totalOut := len(dataCW) + numBlocks*spec.ecPerBlock
	out := make([]byte, 0, totalOut)

	for i := 0; i < maxDataLen; i++ {
		for _, blk := range dataBlocks {
			if i < len(blk) {
				out = append(out, blk[i])
			}
		}
	}
	for i := 0; i < spec.ecPerBlock; i++ {
		for _, ec := range ecBlocks {
			out = append(out, ec[i])
		}
	}
	return out
}

func setFuncModule(modules, isFunc []bool, size, r, c int, dark bool) {
	if r < 0 || c < 0 || r >= size || c >= size {
		return
	}
	idx := r*size + c
	modules[idx] = dark
	isFunc[idx] = true
}

func placeFunctionPatterns(modules, isFunc []bool, size int, spec qrVersionSpec) {
	// Finder patterns + 1-module separators at top-left, top-right, bottom-left.
	placeFinder(modules, isFunc, size, 0, 0)
	placeFinder(modules, isFunc, size, 0, size-7)
	placeFinder(modules, isFunc, size, size-7, 0)

	placeTimingPatterns(modules, isFunc, size)
	placeAlignmentPatterns(modules, isFunc, size, spec.alignCenters)
	reserveFormatAreas(modules, isFunc, size)

	// Dark module at (4*version + 9, 8) == (size - 8, 8).
	setFuncModule(modules, isFunc, size, size-8, 8, true)

	if spec.version >= 7 {
		placeVersionInfo(modules, isFunc, size, spec.version)
	}
}

func placeTimingPatterns(modules, isFunc []bool, size int) {
	for i := 8; i < size-8; i++ {
		dark := i%2 == 0
		setFuncModule(modules, isFunc, size, 6, i, dark)
		setFuncModule(modules, isFunc, size, i, 6, dark)
	}
}

func placeAlignmentPatterns(modules, isFunc []bool, size int, alignCenters []int) {
	for _, r := range alignCenters {
		for _, c := range alignCenters {
			// Skip alignment centers overlapping the three finder regions.
			if (r <= 8 && c <= 8) || (r <= 8 && c >= size-9) || (r >= size-9 && c <= 8) {
				continue
			}
			placeAlignment(modules, isFunc, size, r, c)
		}
	}
}

func reserveFormatAreas(modules, isFunc []bool, size int) {
	for i := 0; i <= 8; i++ {
		if i != 6 {
			setFuncModule(modules, isFunc, size, 8, i, false)
			setFuncModule(modules, isFunc, size, i, 8, false)
		}
	}
	for i := size - 8; i < size; i++ {
		setFuncModule(modules, isFunc, size, 8, i, false)
	}
	for i := size - 7; i < size; i++ {
		setFuncModule(modules, isFunc, size, i, 8, false)
	}
}

func placeVersionInfo(modules, isFunc []bool, size, version int) {
	vBits := computeVersionBits(version)
	for i := 0; i < 18; i++ {
		dark := ((vBits >> uint(i)) & 1) != 0
		a := size - 11 + (i % 3)
		b := i / 3
		// Bottom-left block and top-right block.
		setFuncModule(modules, isFunc, size, a, b, dark)
		setFuncModule(modules, isFunc, size, b, a, dark)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func placeFinder(modules, isFunc []bool, size, top, left int) {
	for dr := -1; dr <= 7; dr++ {
		for dc := -1; dc <= 7; dc++ {
			r, c := top+dr, left+dc
			if r < 0 || c < 0 || r >= size || c >= size {
				continue
			}
			dist := max(absInt(dr-3), absInt(dc-3))
			dark := dist <= 1 || dist == 3
			setFuncModule(modules, isFunc, size, r, c, dark)
		}
	}
}

func placeAlignment(modules, isFunc []bool, size, centerR, centerC int) {
	for dr := -2; dr <= 2; dr++ {
		for dc := -2; dc <= 2; dc++ {
			dist := max(absInt(dr), absInt(dc))
			dark := dist == 0 || dist == 2
			setFuncModule(modules, isFunc, size, centerR+dr, centerC+dc, dark)
		}
	}
}

func placeCodewords(modules, isFunc []bool, size int, codewords []byte) {
	bitIdx := 0
	totalBits := len(codewords) * 8
	upward := true

	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			// Skip vertical timing pattern column.
			right = 5
		}
		for step := 0; step < size; step++ {
			r := step
			if upward {
				r = size - 1 - step
			}
			for dx := 0; dx < 2; dx++ {
				c := right - dx
				idx := r*size + c
				if isFunc[idx] {
					continue
				}
				dark := false
				if bitIdx < totalBits {
					cw := codewords[bitIdx/8]
					dark = ((cw >> uint(7-(bitIdx%8))) & 1) != 0
					bitIdx++
				}
				modules[idx] = dark
			}
		}
		upward = !upward
	}
}

func applyMask(modules, isFunc []bool, size, mask int) {
	for r := 0; r < size; r++ {
		for c := 0; c < size; c++ {
			idx := r*size + c
			if isFunc[idx] {
				continue
			}
			if maskCondition(mask, r, c) {
				modules[idx] = !modules[idx]
			}
		}
	}
}

func maskCondition(mask, r, c int) bool {
	switch mask {
	case 0:
		return (r+c)%2 == 0
	case 1:
		return r%2 == 0
	case 2:
		return c%3 == 0
	case 3:
		return (r+c)%3 == 0
	case 4:
		return (r/2+c/3)%2 == 0
	case 5:
		return (r*c)%2+(r*c)%3 == 0
	case 6:
		return ((r*c)%2+(r*c)%3)%2 == 0
	case 7:
		return ((r+c)%2+(r*c)%3)%2 == 0
	default:
		return false
	}
}

// ISO/IEC 18004 EC Level M indicator bits: 00.
const qrECLevelMBits = 0x0

// computeFormatBits returns the 15-bit BCH(15,5) format information XORed with 0x5412.
func computeFormatBits(ecLevelBits, mask int) uint16 {
	//nolint:gosec // G115: masked to 5-bit non-negative range [0, 31].
	data := uint32((ecLevelBits&0x3)<<3 | (mask & 0x7))
	rem := data << 10
	for bit := 14; bit >= 10; bit-- {
		if (rem>>uint(bit))&1 != 0 {
			rem ^= 0x537 << uint(bit-10)
		}
	}
	//nolint:gosec // G115: 15-bit BCH codeword fits strictly within uint16 [0, 0x7fff].
	return uint16((((data << 10) | rem) ^ 0x5412) & 0x7fff)
}

// computeVersionBits returns the 18-bit BCH(18,6) version information for Version >= 7.
func computeVersionBits(version int) uint32 {
	data := uint32(version & 0x3f)
	rem := data << 12
	for bit := 17; bit >= 12; bit-- {
		if (rem>>uint(bit))&1 != 0 {
			rem ^= 0x1f25 << uint(bit-12)
		}
	}
	return (data << 12) | rem
}

func writeFormatBits(modules []bool, size, ecLevelBits, mask int) {
	bits := computeFormatBits(ecLevelBits, mask)
	bit := func(pos uint) bool {
		return ((bits >> pos) & 1) != 0
	}

	// Copy 1 around top-left finder: bits 14..8 horizontally on row 8, bits 7..0 vertically on col 8.
	modules[8*size+0] = bit(14)
	modules[8*size+1] = bit(13)
	modules[8*size+2] = bit(12)
	modules[8*size+3] = bit(11)
	modules[8*size+4] = bit(10)
	modules[8*size+5] = bit(9)
	modules[8*size+7] = bit(8)
	modules[8*size+8] = bit(7)
	modules[7*size+8] = bit(6)
	modules[5*size+8] = bit(5)
	modules[4*size+8] = bit(4)
	modules[3*size+8] = bit(3)
	modules[2*size+8] = bit(2)
	modules[1*size+8] = bit(1)
	modules[0*size+8] = bit(0)

	// Copy 2: bits 14..8 on bottom-left col 8, bits 7..0 on top-right row 8.
	for i := 0; i < 7; i++ {
		modules[(size-1-i)*size+8] = bit(uint(14 - i))
	}
	for i := 0; i < 8; i++ {
		modules[8*size+(size-8+i)] = bit(uint(7 - i))
	}
}

// evaluateMaskPenalty computes the ISO/IEC 18004 Section 7.8.3.1 total penalty score (N1 + N2 + N3 + N4).
func evaluateMaskPenalty(modules []bool, size int) int {
	return maskPenaltyRuns(modules, size) +
		maskPenaltyBlocks(modules, size) +
		maskPenaltyFinderLike(modules, size) +
		maskPenaltyBalance(modules, size)
}

// Rule 1: runs of 5+ consecutive same-color modules in rows and columns.
func maskPenaltyRuns(modules []bool, size int) int {
	penalty := 0
	for r := 0; r < size; r++ {
		rowStart := r * size
		penalty += lineRunPenalty(size, func(c int) bool { return modules[rowStart+c] })
	}
	for c := 0; c < size; c++ {
		penalty += lineRunPenalty(size, func(r int) bool { return modules[r*size+c] })
	}
	return penalty
}

func lineRunPenalty(length int, at func(int) bool) int {
	penalty := 0
	runColor := at(0)
	runLen := 1
	for i := 1; i < length; i++ {
		if at(i) == runColor {
			runLen++
			continue
		}
		if runLen >= 5 {
			penalty += 3 + (runLen - 5)
		}
		runColor = !runColor
		runLen = 1
	}
	if runLen >= 5 {
		penalty += 3 + (runLen - 5)
	}
	return penalty
}

// Rule 2: 2x2 blocks of identical color.
func maskPenaltyBlocks(modules []bool, size int) int {
	penalty := 0
	for r := 0; r < size-1; r++ {
		row0 := r * size
		row1 := (r + 1) * size
		for c := 0; c < size-1; c++ {
			v := modules[row0+c]
			topRight := modules[row0+c+1]
			botLeft := modules[row1+c]
			botRight := modules[row1+c+1]
			if v == topRight && topRight == botLeft && botLeft == botRight {
				penalty += 3
			}
		}
	}
	return penalty
}

// Rule 3: finder-like 1:1:3:1:1 patterns with 4 light modules on either side.
func maskPenaltyFinderLike(modules []bool, size int) int {
	penalty := 0
	for r := 0; r < size; r++ {
		for c := 0; c <= size-11; c++ {
			if matchFinderLikeRow(modules, size, r, c) {
				penalty += 40
			}
		}
	}
	for c := 0; c < size; c++ {
		for r := 0; r <= size-11; r++ {
			if matchFinderLikeCol(modules, size, r, c) {
				penalty += 40
			}
		}
	}
	return penalty
}

// Rule 4: balance of dark modules vs 50%.
func maskPenaltyBalance(modules []bool, size int) int {
	darkCount := 0
	for _, m := range modules {
		if m {
			darkCount++
		}
	}
	total := size * size
	diff := absInt(2*darkCount - total)
	return ((diff * 10) / total) * 10
}

var (
	finderLikePatternA = [11]bool{true, false, true, true, true, false, true, false, false, false, false}
	finderLikePatternB = [11]bool{false, false, false, false, true, false, true, true, true, false, true}
)

func matchFinderPattern(at func(int) bool) bool {
	matchA, matchB := true, true
	for i := 0; i < len(finderLikePatternA); i++ {
		v := at(i)
		if v != finderLikePatternA[i] {
			matchA = false
		}
		if v != finderLikePatternB[i] {
			matchB = false
		}
		if !matchA && !matchB {
			return false
		}
	}
	return matchA || matchB
}

func matchFinderLikeRow(modules []bool, size, r, c int) bool {
	base := r*size + c
	return matchFinderPattern(func(i int) bool { return modules[base+i] })
}

func matchFinderLikeCol(modules []bool, size, r, c int) bool {
	return matchFinderPattern(func(i int) bool { return modules[(r+i)*size+c] })
}
