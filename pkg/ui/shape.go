package ui

// Arabic letters change shape with their neighbours. Terminals that shape
// text themselves do it on the cells in paint order, which is reversed for
// RTL text, so joins land on the wrong side and reversed "ال" turns into a
// lam-alef ligature that leaves an empty cell behind. shape picks the
// contextual form from logical order and emits Arabic Presentation Forms,
// which no terminal re-joins, so the result looks the same everywhere and
// per-letter colours no longer split words.

type joining uint8

const (
	joinNone joining = iota
	joinRight
	joinDual
	joinCausing
	joinTransparent
)

type forms struct{ iso, fin, ini, med rune }

var arabicForms = map[rune]forms{
	0x0622: {0xFE81, 0xFE82, 0, 0},
	0x0623: {0xFE83, 0xFE84, 0, 0},
	0x0624: {0xFE85, 0xFE86, 0, 0},
	0x0625: {0xFE87, 0xFE88, 0, 0},
	0x0626: {0xFE89, 0xFE8A, 0xFE8B, 0xFE8C},
	0x0627: {0xFE8D, 0xFE8E, 0, 0},
	0x0628: {0xFE8F, 0xFE90, 0xFE91, 0xFE92},
	0x0629: {0xFE93, 0xFE94, 0, 0},
	0x062A: {0xFE95, 0xFE96, 0xFE97, 0xFE98},
	0x062B: {0xFE99, 0xFE9A, 0xFE9B, 0xFE9C},
	0x062C: {0xFE9D, 0xFE9E, 0xFE9F, 0xFEA0},
	0x062D: {0xFEA1, 0xFEA2, 0xFEA3, 0xFEA4},
	0x062E: {0xFEA5, 0xFEA6, 0xFEA7, 0xFEA8},
	0x062F: {0xFEA9, 0xFEAA, 0, 0},
	0x0630: {0xFEAB, 0xFEAC, 0, 0},
	0x0631: {0xFEAD, 0xFEAE, 0, 0},
	0x0632: {0xFEAF, 0xFEB0, 0, 0},
	0x0633: {0xFEB1, 0xFEB2, 0xFEB3, 0xFEB4},
	0x0634: {0xFEB5, 0xFEB6, 0xFEB7, 0xFEB8},
	0x0635: {0xFEB9, 0xFEBA, 0xFEBB, 0xFEBC},
	0x0636: {0xFEBD, 0xFEBE, 0xFEBF, 0xFEC0},
	0x0637: {0xFEC1, 0xFEC2, 0xFEC3, 0xFEC4},
	0x0638: {0xFEC5, 0xFEC6, 0xFEC7, 0xFEC8},
	0x0639: {0xFEC9, 0xFECA, 0xFECB, 0xFECC},
	0x063A: {0xFECD, 0xFECE, 0xFECF, 0xFED0},
	0x0641: {0xFED1, 0xFED2, 0xFED3, 0xFED4},
	0x0642: {0xFED5, 0xFED6, 0xFED7, 0xFED8},
	0x0643: {0xFED9, 0xFEDA, 0xFEDB, 0xFEDC},
	0x0644: {0xFEDD, 0xFEDE, 0xFEDF, 0xFEE0},
	0x0645: {0xFEE1, 0xFEE2, 0xFEE3, 0xFEE4},
	0x0646: {0xFEE5, 0xFEE6, 0xFEE7, 0xFEE8},
	0x0647: {0xFEE9, 0xFEEA, 0xFEEB, 0xFEEC},
	0x0648: {0xFEED, 0xFEEE, 0, 0},
	0x0649: {0xFEEF, 0xFEF0, 0xFBE8, 0xFBE9},
	0x064A: {0xFEF1, 0xFEF2, 0xFEF3, 0xFEF4},
	0x067E: {0xFB56, 0xFB57, 0xFB58, 0xFB59},
	0x0686: {0xFB7A, 0xFB7B, 0xFB7C, 0xFB7D},
	0x0698: {0xFB8A, 0xFB8B, 0, 0},
	0x06A9: {0xFB8E, 0xFB8F, 0xFB90, 0xFB91},
	0x06AF: {0xFB92, 0xFB93, 0xFB94, 0xFB95},
	0x06CC: {0xFBFC, 0xFBFD, 0xFBFE, 0xFBFF},
}

const lam = 0x0644

// lamAlef maps the alef that follows a lam to the ligature's isolated and
// final forms.
var lamAlef = map[rune][2]rune{
	0x0622: {0xFEF5, 0xFEF6},
	0x0623: {0xFEF7, 0xFEF8},
	0x0625: {0xFEF9, 0xFEFA},
	0x0627: {0xFEFB, 0xFEFC},
}

func isLamAlef(r rune) bool { return r >= 0xFEF5 && r <= 0xFEFC }

func joiningOf(r rune) joining {
	if f, ok := arabicForms[r]; ok {
		if f.ini != 0 {
			return joinDual
		}
		return joinRight
	}
	switch {
	case r == 0x0640 || r == 0x200D: // tatweel, zero width joiner
		return joinCausing
	case isMark(r):
		return joinTransparent
	}
	return joinNone
}

// neighbour returns the joining type of the nearest non-transparent rune
// before (step -1) or after (step +1) position i.
func neighbour(line []rune, i, step int) joining {
	for j := i + step; j >= 0 && j < len(line); j += step {
		if t := joiningOf(line[j]); t != joinTransparent {
			return t
		}
	}
	return joinNone
}

// shape returns line with Arabic letters replaced by their contextual
// presentation forms. The result has the same length as line; the alef of a
// lam-alef ligature is folded into the lam's cell and set to 0.
func shape(line []rune) []rune {
	out := make([]rune, len(line))
	for i := 0; i < len(line); i++ {
		r := line[i]
		f, ok := arabicForms[r]
		if !ok {
			out[i] = r
			continue
		}
		prev := neighbour(line, i, -1)
		joinsPrev := prev == joinDual || prev == joinCausing

		if r == lam && i+1 < len(line) {
			if lig, ok := lamAlef[line[i+1]]; ok {
				out[i] = lig[0]
				if joinsPrev {
					out[i] = lig[1]
				}
				out[i+1] = 0
				i++
				continue
			}
		}

		next := neighbour(line, i, 1)
		joinsNext := f.ini != 0 && (next == joinRight || next == joinDual || next == joinCausing)
		switch {
		case joinsPrev && joinsNext:
			out[i] = f.med
		case joinsPrev:
			out[i] = f.fin
		case joinsNext:
			out[i] = f.ini
		default:
			out[i] = f.iso
		}
	}
	return out
}
