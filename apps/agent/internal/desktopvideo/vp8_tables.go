package desktopvideo

// The fixed tables of VP8, as RFC 6386 (the VP8 specification) gives them.
// They are data from the specification, not code.

const (
	numTypes    = 4  // block types: Y after Y2, Y2, chroma, Y with its DC
	numBands    = 8  // coefficient positions grouped by how alike they are
	numContexts = 3  // how many neighbours (or the last token) were non-zero
	numNodes    = 11 // branches of the token tree

	// Block types (RFC 6386 section 13.3).
	typeYNoDC  = 0
	typeY2     = 1
	typeChroma = 2
)

// Intra prediction modes of a 16x16 luma or 8x8 chroma block, and the
// inter modes, in the order the specification numbers them.
const (
	predDC = iota
	predV
	predH
	predTM
)

// vp8Bands maps a coefficient's position in scan order to its band; the
// 17th entry stands for "after the last".
var vp8Bands = [17]uint8{0, 1, 2, 3, 6, 4, 5, 6, 6, 6, 6, 6, 6, 6, 6, 7, 0}

// vp8Zigzag is the scan order of a 4x4 block's coefficients.
var vp8Zigzag = [16]uint8{0, 1, 4, 8, 5, 2, 3, 6, 9, 12, 13, 10, 7, 11, 14, 15}

// Extra-bit probabilities of the larger token categories (DCT_CAT3 to 6);
// categories 1 and 2 use 159, and 165 then 145.
var vp8Cat3456 = [4][]uint8{
	{173, 148, 140},
	{176, 155, 140, 135},
	{180, 157, 141, 134, 130},
	{254, 254, 243, 230, 196, 177, 153, 140, 133, 130, 129},
}

// Quantizer step sizes by quantizer index (RFC 6386 section 14.1).
var vp8DCQ = [128]int32{
	4, 5, 6, 7, 8, 9, 10, 10, 11, 12, 13, 14, 15, 16, 17, 17,
	18, 19, 20, 20, 21, 21, 22, 22, 23, 23, 24, 25, 25, 26, 27, 28,
	29, 30, 31, 32, 33, 34, 35, 36, 37, 37, 38, 39, 40, 41, 42, 43,
	44, 45, 46, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58,
	59, 60, 61, 62, 63, 64, 65, 66, 67, 68, 69, 70, 71, 72, 73, 74,
	75, 76, 76, 77, 78, 79, 80, 81, 82, 83, 84, 85, 86, 87, 88, 89,
	91, 93, 95, 96, 98, 100, 101, 102, 104, 106, 108, 110, 112, 114, 116, 118,
	122, 124, 126, 128, 130, 132, 134, 136, 138, 140, 143, 145, 148, 151, 154, 157,
}

var vp8ACQ = [128]int32{
	4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19,
	20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35,
	36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51,
	52, 53, 54, 55, 56, 57, 58, 60, 62, 64, 66, 68, 70, 72, 74, 76,
	78, 80, 82, 84, 86, 88, 90, 92, 94, 96, 98, 100, 102, 104, 106, 108,
	110, 112, 114, 116, 119, 122, 125, 128, 131, 134, 137, 140, 143, 146, 149, 152,
	155, 158, 161, 164, 167, 170, 173, 177, 181, 185, 189, 193, 197, 201, 205, 209,
	213, 217, 221, 225, 229, 234, 239, 245, 249, 254, 259, 264, 269, 274, 279, 284,
}

// Mode probabilities: on key frames, and the defaults of inter frames.
var (
	vp8KeyYModeProbs  = [4]uint8{145, 156, 163, 128}
	vp8KeyUVModeProbs = [3]uint8{142, 114, 183}
	vp8YModeProbs     = [4]uint8{112, 86, 140, 37}
	vp8UVModeProbs    = [3]uint8{162, 101, 204}
	vp8ModeContexts   = [6][4]uint8{
		{7, 1, 1, 143},
		{14, 18, 14, 107},
		{135, 64, 57, 68},
		{60, 56, 128, 65},
		{159, 134, 128, 34},
		{234, 188, 128, 28},
	}
)

// Motion vector probabilities (RFC 6386 section 17.2): for rows, then
// columns, in the order is-short, sign, the short tree (7), the long bits
// (10).
const (
	mvIsShort = 0
	mvSign    = 1
	mvShort   = 2
	mvLong    = 9
	mvProbs   = 19
)

var (
	vp8MVProbs = [2][mvProbs]uint8{
		{162, 128, 225, 146, 172, 147, 214, 39, 156, 128, 129, 132, 75, 145, 178, 206, 239, 254, 254},
		{164, 128, 204, 170, 119, 235, 140, 230, 228, 128, 130, 130, 74, 148, 180, 203, 236, 254, 254},
	}
	vp8MVUpdateProbs = [2][mvProbs]uint8{
		{237, 246, 253, 253, 254, 254, 254, 254, 254, 254, 254, 254, 254, 254, 250, 250, 252, 254, 254},
		{231, 243, 245, 253, 254, 254, 254, 254, 254, 254, 254, 254, 254, 254, 251, 251, 254, 254, 254},
	}
)

// vp8Quant is the step size of each kind of coefficient for one quantizer
// index, as the decoder derives it (RFC 6386 section 14.1).
type vp8Quant struct {
	y1DC, y1AC, y2DC, y2AC, uvDC, uvAC int32
}

func vp8Quantizer(q int) vp8Quant {
	q = min(max(q, 0), 127)
	y2AC := vp8ACQ[q] * 155 / 100
	if y2AC < 8 {
		y2AC = 8
	}
	return vp8Quant{
		y1DC: vp8DCQ[q],
		y1AC: vp8ACQ[q],
		y2DC: vp8DCQ[q] * 2,
		y2AC: y2AC,
		uvDC: min(vp8DCQ[q], 132),
		uvAC: vp8ACQ[q],
	}
}
