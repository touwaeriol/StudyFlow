package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

// ParseOLEEquationNative extracts the "Equation Native" stream from an OLE2 CFBF (.bin)
// file and converts its MathType MTEF v5 payload into clean LaTeX.
func ParseOLEEquationNative(oleData []byte) (string, error) {
	stream, err := extractCFBFStream(oleData, "Equation Native")
	if err != nil {
		return "", err
	}
	if len(stream) < 34 {
		return "", fmt.Errorf("Equation Native stream too short (%d)", len(stream))
	}
	cbHdr := int(binary.LittleEndian.Uint16(stream[0:2]))
	cbObj := int(binary.LittleEndian.Uint32(stream[8:12]))
	if cbHdr < 28 || cbHdr >= len(stream) {
		cbHdr = 28
	}
	end := cbHdr + cbObj
	if end > len(stream) || cbObj <= 0 {
		end = len(stream)
	}
	mtef := stream[cbHdr:end]
	return decodeMTEFv5(mtef)
}

func extractCFBFStream(data []byte, targetName string) ([]byte, error) {
	cfbfMagic := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	if len(data) < 512 || !bytes.HasPrefix(data, cfbfMagic) {
		return nil, fmt.Errorf("not a valid CFBF container")
	}
	secShift := binary.LittleEndian.Uint16(data[30:32])
	miniShift := binary.LittleEndian.Uint16(data[32:34])
	if secShift < 7 || secShift > 16 || miniShift < 4 || miniShift > 12 {
		return nil, fmt.Errorf("invalid CFBF sector shifts")
	}
	secSize := 1 << secShift
	miniSize := 1 << miniShift

	firstDirSec := binary.LittleEndian.Uint32(data[48:52])
	miniCutoff := binary.LittleEndian.Uint32(data[56:60])
	firstMiniFATSec := binary.LittleEndian.Uint32(data[60:64])

	getSector := func(secID uint32) []byte {
		off := int(secID+1) * secSize
		if off < 0 || off+secSize > len(data) {
			return nil
		}
		return data[off : off+secSize]
	}

	// Build FAT from first 109 DIFAT entries in header
	var fat []uint32
	for i := 0; i < 109; i++ {
		off := 76 + i*4
		difatSec := binary.LittleEndian.Uint32(data[off : off+4])
		if difatSec >= 0xFFFFFFFC {
			break
		}
		sb := getSector(difatSec)
		if sb == nil {
			break
		}
		for j := 0; j+4 <= len(sb); j += 4 {
			fat = append(fat, binary.LittleEndian.Uint32(sb[j:j+4]))
		}
	}

	readChain := func(startSec uint32) []byte {
		var buf bytes.Buffer
		cur := startSec
		visited := 0
		for cur < 0xFFFFFFFC && int(cur) < len(fat) && visited < 4096 {
			sb := getSector(cur)
			if sb == nil {
				break
			}
			buf.Write(sb)
			cur = fat[cur]
			visited++
		}
		return buf.Bytes()
	}

	dirBytes := readChain(firstDirSec)
	if len(dirBytes) < 128 {
		return nil, fmt.Errorf("empty CFBF directory")
	}

	type dirEntry struct {
		name     string
		objType  byte
		startSec uint32
		size     uint32
	}
	var entries []dirEntry
	for off := 0; off+128 <= len(dirBytes); off += 128 {
		eb := dirBytes[off : off+128]
		nameBytesLen := int(binary.LittleEndian.Uint16(eb[64:66]))
		objType := eb[66]
		if objType == 0 || nameBytesLen < 2 || nameBytesLen > 64 {
			continue
		}
		var u16 []uint16
		for i := 0; i+2 <= nameBytesLen-2; i += 2 {
			u16 = append(u16, binary.LittleEndian.Uint16(eb[i:i+2]))
		}
		name := string(utf16.Decode(u16))
		startSec := binary.LittleEndian.Uint32(eb[116:120])
		size := binary.LittleEndian.Uint32(eb[120:124])
		entries = append(entries, dirEntry{
			name:     name,
			objType:  objType,
			startSec: startSec,
			size:     size,
		})
	}

	var rootEntry *dirEntry
	var targetEntry *dirEntry
	for i := range entries {
		if entries[i].objType == 5 && rootEntry == nil {
			rootEntry = &entries[i]
		}
		if strings.EqualFold(entries[i].name, targetName) {
			targetEntry = &entries[i]
		}
	}
	if targetEntry == nil {
		return nil, fmt.Errorf("stream %q not found", targetName)
	}

	if targetEntry.size >= miniCutoff || rootEntry == nil {
		raw := readChain(targetEntry.startSec)
		if int(targetEntry.size) <= len(raw) {
			return raw[:targetEntry.size], nil
		}
		return raw, nil
	}

	// MiniStream read
	miniStream := readChain(rootEntry.startSec)
	var miniFAT []uint32
	if firstMiniFATSec < 0xFFFFFFFC {
		mfBytes := readChain(firstMiniFATSec)
		for j := 0; j+4 <= len(mfBytes); j += 4 {
			miniFAT = append(miniFAT, binary.LittleEndian.Uint32(mfBytes[j:j+4]))
		}
	}

	var out bytes.Buffer
	cur := targetEntry.startSec
	visited := 0
	for cur < 0xFFFFFFFC && visited < 4096 {
		off := int(cur) * miniSize
		if off < 0 || off+miniSize > len(miniStream) {
			break
		}
		out.Write(miniStream[off : off+miniSize])
		if int(cur) >= len(miniFAT) {
			break
		}
		cur = miniFAT[cur]
		visited++
	}
	res := out.Bytes()
	if int(targetEntry.size) <= len(res) {
		return res[:targetEntry.size], nil
	}
	return res, nil
}

type mtefReader struct {
	b   []byte
	pos int
}

func (r *mtefReader) eof() bool {
	return r.pos >= len(r.b)
}

func (r *mtefReader) peek() byte {
	if r.pos >= len(r.b) {
		return 0
	}
	return r.b[r.pos]
}

func (r *mtefReader) readByte() (byte, bool) {
	if r.pos >= len(r.b) {
		return 0, false
	}
	v := r.b[r.pos]
	r.pos++
	return v, true
}

func (r *mtefReader) readU16() (uint16, bool) {
	if r.pos+2 > len(r.b) {
		return 0, false
	}
	v := binary.LittleEndian.Uint16(r.b[r.pos : r.pos+2])
	r.pos += 2
	return v, true
}

// MTEF v5 unsigned int: if < 0xFF, 1 byte; if 0xFF, followed by 2-byte uint16LE.
func (r *mtefReader) readUInt() (int, bool) {
	b, ok := r.readByte()
	if !ok {
		return 0, false
	}
	if b < 0xFF {
		return int(b), true
	}
	u, ok := r.readU16()
	return int(u), ok
}

// MTEF v5 signed int: unsigned int biased by 128 (for 1-byte) or 32768 (for 2-byte).
func (r *mtefReader) readSInt() (int, bool) {
	b, ok := r.readByte()
	if !ok {
		return 0, false
	}
	if b < 0xFF {
		return int(b) - 128, true
	}
	u, ok := r.readU16()
	return int(u) - 32768, ok
}

func (r *mtefReader) readCString() (string, bool) {
	start := r.pos
	for r.pos < len(r.b) {
		if r.b[r.pos] == 0 {
			s := string(r.b[start:r.pos])
			r.pos++
			return s, true
		}
		r.pos++
	}
	return string(r.b[start:]), false
}

func (r *mtefReader) skipNibbleArray(count int) {
	if count <= 0 {
		return
	}
	high := true
	var cur byte
	seen := 0
	for seen < count {
		var nib byte
		if high {
			b, ok := r.readByte()
			if !ok {
				return
			}
			cur = b
			nib = (cur >> 4) & 0x0F
			high = false
		} else {
			nib = cur & 0x0F
			high = true
		}
		if nib == 0x0F {
			seen++
		}
	}
}

func decodeMTEFv5(mtef []byte) (string, error) {
	if len(mtef) < 7 || mtef[0] != 5 {
		return "", fmt.Errorf("not MTEF v5")
	}
	r := &mtefReader{b: mtef, pos: 5}
	// appKey null-terminated string + eqnOpts byte
	if _, ok := r.readCString(); !ok {
		return "", fmt.Errorf("truncated MTEF appKey")
	}
	if _, ok := r.readByte(); !ok {
		return "", fmt.Errorf("truncated MTEF eqnOpts")
	}

	var parts []string
	for !r.eof() {
		tag, ok := r.readByte()
		if !ok {
			break
		}
		if tag == 0 {
			continue
		}
		s := parseMTEFRecord(r, tag)
		if s != "" {
			parts = append(parts, s)
		}
	}
	out := strings.TrimSpace(strings.Join(parts, ""))
	return cleanMTEFLaTeX(out), nil
}

const (
	mtefEND            = 0
	mtefLINE           = 1
	mtefCHAR           = 2
	mtefTMPL           = 3
	mtefPILE           = 4
	mtefMATRIX         = 5
	mtefEMBELL         = 6
	mtefRULER          = 7
	mtefFONT_STYLE_DEF = 8
	mtefSIZE           = 9
	mtefFULL           = 10
	mtefSUB            = 11
	mtefSUB2           = 12
	mtefSYM            = 13
	mtefSUBSYM         = 14
	mtefCOLOR          = 15
	mtefCOLOR_DEF      = 16
	mtefFONT_DEF       = 17
	mtefEQN_PREFS      = 18
	mtefENCODING_DEF   = 19

	optMtefNudge         = 0x08
	optLineNull          = 0x01
	optLineLspace        = 0x04
	optLpRuler           = 0x02
	optCharEmbell        = 0x01
	optCharFuncStart     = 0x02
	optCharEncChar8      = 0x04
	optCharEncChar16     = 0x10
	optCharEncNoMtcode   = 0x20
	optColorCMYK         = 0x01
	optColorSpot         = 0x02
	optColorName         = 0x04
)

func (r *mtefReader) skipNudgeIf(opts byte) {
	if (opts & optMtefNudge) != 0 {
		b1, ok1 := r.readByte()
		b2, ok2 := r.readByte()
		if ok1 && ok2 && b1 == 128 && b2 == 128 {
			r.readU16()
			r.readU16()
		}
	}
}

func (r *mtefReader) skipRulerRecord() {
	nStops, ok := r.readByte()
	if !ok {
		return
	}
	for i := 0; i < int(nStops); i++ {
		r.readByte()
		r.readU16()
	}
}

func parseMTEFObjectList(r *mtefReader) string {
	var sb strings.Builder
	for !r.eof() {
		tag, ok := r.readByte()
		if !ok || tag == mtefEND {
			break
		}
		sb.WriteString(parseMTEFRecord(r, tag))
	}
	return sb.String()
}

func parseMTEFSlots(r *mtefReader) []string {
	var slots []string
	for !r.eof() {
		tag, ok := r.readByte()
		if !ok || tag == mtefEND {
			break
		}
		switch tag {
		case mtefLINE:
			slots = append(slots, parseMTEFLine(r))
		case mtefPILE:
			slots = append(slots, parseMTEFPile(r))
		case mtefMATRIX:
			slots = append(slots, parseMTEFMatrix(r))
		default:
			// Sizing / color / font records do not consume a slot
			_ = parseMTEFRecord(r, tag)
		}
	}
	return slots
}

func parseMTEFLine(r *mtefReader) string {
	opts, ok := r.readByte()
	if !ok {
		return ""
	}
	r.skipNudgeIf(opts)
	if (opts & optLineLspace) != 0 {
		r.readU16()
	}
	if (opts & optLpRuler) != 0 {
		// Embedded RULER record starts with tag=7
		if r.peek() == mtefRULER {
			r.readByte()
		}
		r.skipRulerRecord()
	}
	if (opts & optLineNull) != 0 {
		return ""
	}
	return parseMTEFObjectList(r)
}

func parseMTEFRecord(r *mtefReader, tag byte) string {
	if tag >= 100 {
		// Future record: skip length byte(s)
		ln, ok := r.readUInt()
		if ok && r.pos+ln <= len(r.b) {
			r.pos += ln
		}
		return ""
	}

	switch tag {
	case mtefLINE:
		return parseMTEFLine(r)

	case mtefCHAR:
		opts, ok := r.readByte()
		if !ok {
			return ""
		}
		r.skipNudgeIf(opts)
		typeface, _ := r.readSInt()
		_ = typeface
		var mtcode uint16
		if (opts & optCharEncNoMtcode) == 0 {
			mtcode, _ = r.readU16()
		}
		if (opts & optCharEncChar8) != 0 {
			b8, _ := r.readByte()
			if mtcode == 0 {
				mtcode = uint16(b8)
			}
		}
		if (opts & optCharEncChar16) != 0 {
			u16, _ := r.readU16()
			if mtcode == 0 {
				mtcode = u16
			}
		}
		ch := mapMTCodeToLaTeX(mtcode)
		if (opts & optCharEmbell) != 0 {
			emb := parseMTEFObjectList(r)
			ch = applyEmbell(ch, emb)
		}
		return ch

	case mtefTMPL:
		opts, ok := r.readByte()
		if !ok {
			return ""
		}
		r.skipNudgeIf(opts)
		selector, _ := r.readByte()
		variation := uint16(0)
		bVar, _ := r.readByte()
		if (bVar & 0x80) != 0 {
			bVar2, _ := r.readByte()
			variation = uint16(bVar&0x7F) | (uint16(bVar2) << 7)
		} else {
			variation = uint16(bVar)
		}
		_ /* tmplOpts */, _ = r.readByte()
		slots := parseMTEFSlots(r)
		return renderMTEFTemplate(selector, variation, slots)

	case mtefPILE:
		return parseMTEFPile(r)

	case mtefMATRIX:
		return parseMTEFMatrix(r)

	case mtefEMBELL:
		opts, ok := r.readByte()
		if !ok {
			return ""
		}
		r.skipNudgeIf(opts)
		embType, _ := r.readByte()
		return fmt.Sprintf("<<EMB:%d>>", embType)

	case mtefRULER:
		r.skipRulerRecord()
		return ""

	case mtefFONT_STYLE_DEF:
		r.readUInt()
		r.readByte()
		return ""

	case mtefSIZE:
		b, ok := r.readByte()
		if !ok {
			return ""
		}
		switch b {
		case 101:
			r.readU16()
		case 100:
			r.readByte()
			r.readU16()
		default:
			r.readByte()
		}
		return ""

	case mtefFULL, mtefSUB, mtefSUB2, mtefSYM, mtefSUBSYM:
		return ""

	case mtefCOLOR:
		r.readUInt()
		return ""

	case mtefCOLOR_DEF:
		opts, ok := r.readByte()
		if !ok {
			return ""
		}
		nvals := 3
		if (opts & optColorCMYK) != 0 {
			nvals = 4
		}
		for i := 0; i < nvals; i++ {
			r.readU16()
		}
		if (opts & optColorSpot) != 0 {
			r.readUInt()
		}
		if (opts & optColorName) != 0 {
			r.readCString()
		}
		return ""

	case mtefFONT_DEF:
		r.readUInt()
		r.readCString()
		return ""

	case mtefEQN_PREFS:
		_, ok := r.readByte() // options
		if !ok {
			return ""
		}
		szCount, _ := r.readUInt()
		r.skipNibbleArray(szCount)
		spCount, _ := r.readUInt()
		r.skipNibbleArray(spCount)
		stCount, _ := r.readUInt()
		for i := 0; i < stCount; i++ {
			c, ok := r.readUInt()
			if !ok {
				break
			}
			if c != 0 {
				r.readByte()
			}
		}
		return ""

	case mtefENCODING_DEF:
		r.readCString()
		return ""
	}
	return ""
}

func parseMTEFPile(r *mtefReader) string {
	opts, ok := r.readByte()
	if !ok {
		return ""
	}
	r.skipNudgeIf(opts)
	r.readByte() // halign
	r.readByte() // valign
	if (opts & optLpRuler) != 0 {
		if r.peek() == mtefRULER {
			r.readByte()
		}
		r.skipRulerRecord()
	}
	rows := parseMTEFSlots(r)
	var nonEmpty []string
	for _, row := range rows {
		if strings.TrimSpace(row) != "" {
			nonEmpty = append(nonEmpty, strings.TrimSpace(row))
		}
	}
	return strings.Join(nonEmpty, ` \\ `)
}

func parseMTEFMatrix(r *mtefReader) string {
	opts, ok := r.readByte()
	if !ok {
		return ""
	}
	r.skipNudgeIf(opts)
	r.readByte() // valign
	r.readByte() // h_just
	r.readByte() // v_just
	rows, _ := r.readByte()
	cols, _ := r.readByte()
	// Row partition lines: floor((rows+1)*2 / 8) or ceil((rows+1)*2 / 8) bytes
	rowPartBytes := (int(rows+1)*2 + 7) / 8
	colPartBytes := (int(cols+1)*2 + 7) / 8
	for i := 0; i < rowPartBytes+colPartBytes; i++ {
		r.readByte()
	}
	cells := parseMTEFSlots(r)
	if rows == 0 || cols == 0 {
		return strings.Join(cells, " ")
	}
	var rowStrs []string
	idx := 0
	for rr := 0; rr < int(rows); rr++ {
		var cStrs []string
		for cc := 0; cc < int(cols); cc++ {
			if idx < len(cells) {
				cStrs = append(cStrs, strings.TrimSpace(cells[idx]))
				idx++
			}
		}
		rowStrs = append(rowStrs, strings.Join(cStrs, " & "))
	}
	return strings.Join(rowStrs, ` \\ `)
}

func renderMTEFTemplate(selector byte, variation uint16, slots []string) string {
	slot := func(i int) string {
		if i < len(slots) {
			return strings.TrimSpace(slots[i])
		}
		return ""
	}

	switch selector {
	case 0: // tmANGLE <...>
		return `\langle ` + slot(0) + `\rangle `
	case 1: // tmPAREN (...)
		body := slot(0)
		l, rr := "(", ")"
		if len(slots) >= 3 {
			if slot(1) != "" {
				l = slot(1)
			}
			if slot(2) != "" {
				rr = slot(2)
			}
		}
		if (variation & 0x01) == 0 && (variation != 0) {
			// check left/right flags: bit0=left, bit1=right when variation!=0
			if (variation & 0x01) == 0 {
				l = ""
			}
			if (variation & 0x02) == 0 {
				rr = ""
			}
		}
		return l + body + rr
	case 2: // tmBRACE {...} (including single-left-brace system of equations!)
		body := slot(0)
		hasLeft := variation == 0 || (variation&0x01) != 0
		hasRight := variation == 0 || (variation&0x02) != 0
		if hasLeft && !hasRight {
			return `\begin{cases} ` + body + ` \end{cases}`
		}
		l, rr := `\{`, `\}`
		if !hasLeft {
			l = ""
		}
		if !hasRight {
			rr = ""
		}
		return l + body + rr
	case 3: // tmBRACK [...]
		return "[" + slot(0) + "]"
	case 4: // tmBAR |...|
		if (variation & 0x04) != 0 {
			return `\|` + slot(0) + `\|`
		}
		return "|" + slot(0) + "|"
	case 5: // tmDBAR ||...||
		return `\|` + slot(0) + `\|`
	case 6: // tmFLOOR
		return `\lfloor ` + slot(0) + `\rfloor `
	case 7: // tmCEILING
		return `\lceil ` + slot(0) + `\rceil `
	case 10: // tmROOT: variation 0 = sqrt, variation 1 = nth root
		if variation == 1 && slot(1) != "" {
			return fmt.Sprintf(`\sqrt[%s]{%s}`, slot(1), slot(0))
		}
		return fmt.Sprintf(`\sqrt{%s}`, slot(0))
	case 11: // tmFRACT
		if (variation & 0x02) != 0 {
			return slot(0) + "/" + slot(1)
		}
		return fmt.Sprintf(`\frac{%s}{%s}`, slot(0), slot(1))
	case 12: // tmUBAR (underbar)
		return fmt.Sprintf(`\underline{%s}`, slot(0))
	case 13: // tmOBAR (overbar)
		return fmt.Sprintf(`\overline{%s}`, slot(0))
	case 14: // tmARROW
		return fmt.Sprintf(`\overrightarrow{%s}`, slot(0))
	case 15, 21: // tmINTEG / sum
		return `\int ` + slot(0)
	case 16: // tmSUM
		return `\sum ` + slot(0)
	case 24: // tmARC
		return fmt.Sprintf(`\overset{\frown}{%s}`, slot(0))
	case 27: // tmSUB (subscript in MTEF v5)
		if len(slots) == 1 {
			return fmt.Sprintf(`_{%s}`, slot(0))
		}
		if len(slots) == 2 {
			if slot(0) == "" {
				return fmt.Sprintf(`_{%s}`, slot(1))
			}
			if slot(1) == "" {
				return fmt.Sprintf(`_{%s}`, slot(0))
			}
			return fmt.Sprintf(`{%s}_{%s}`, slot(0), slot(1))
		}
		base, sub, sup := slot(0), slot(1), slot(2)
		res := base
		if sub != "" {
			res += "_{" + sub + "}"
		}
		if sup != "" {
			res += "^{" + sup + "}"
		}
		return res
	case 28: // tmSUP (superscript in MTEF v5)
		if len(slots) == 1 {
			return fmt.Sprintf(`^{%s}`, slot(0))
		}
		if len(slots) == 2 {
			if slot(0) == "" {
				return fmt.Sprintf(`^{%s}`, slot(1))
			}
			if slot(1) == "" {
				return fmt.Sprintf(`^{%s}`, slot(0))
			}
			return fmt.Sprintf(`{%s}^{%s}`, slot(0), slot(1))
		}
		base, sub, sup := slot(0), slot(1), slot(2)
		res := base
		if sub != "" {
			res += "_{" + sub + "}"
		}
		if sup != "" {
			res += "^{" + sup + "}"
		}
		return res
	case 29: // tmSUBSUP
		if len(slots) == 2 {
			return fmt.Sprintf(`_{%s}^{%s}`, slot(0), slot(1))
		}
		base, sub, sup := slot(0), slot(1), slot(2)
		res := base
		if sub != "" {
			res += "_{" + sub + "}"
		}
		if sup != "" {
			res += "^{" + sup + "}"
		}
		return res
	default:
		var nonEmpty []string
		for _, s := range slots {
			if strings.TrimSpace(s) != "" {
				nonEmpty = append(nonEmpty, strings.TrimSpace(s))
			}
		}
		return strings.Join(nonEmpty, " ")
	}
}

func applyEmbell(ch, emb string) string {
	switch {
	case strings.Contains(emb, "<<EMB:2>>"):
		return fmt.Sprintf(`\dot{%s}`, ch)
	case strings.Contains(emb, "<<EMB:3>>"):
		return fmt.Sprintf(`\ddot{%s}`, ch)
	case strings.Contains(emb, "<<EMB:5>>"):
		return ch + "'"
	case strings.Contains(emb, "<<EMB:6>>"):
		return ch + "''"
	case strings.Contains(emb, "<<EMB:8>>"):
		return fmt.Sprintf(`\tilde{%s}`, ch)
	case strings.Contains(emb, "<<EMB:9>>"):
		return fmt.Sprintf(`\hat{%s}`, ch)
	case strings.Contains(emb, "<<EMB:11>>"), strings.Contains(emb, "<<EMB:12>>"):
		return fmt.Sprintf(`\overrightarrow{%s}`, ch)
	case strings.Contains(emb, "<<EMB:17>>"):
		return fmt.Sprintf(`\overline{%s}`, ch)
	default:
		return ch
	}
}

func mapMTCodeToLaTeX(code uint16) string {
	if code == 0 {
		return ""
	}
	switch code {
	case 0x00B0, 0xF0B0:
		return `^{\circ}`
	case 0x00B1, 0xF0B1:
		return `\pm `
	case 0x00D7, 0xF0B4:
		return `\times `
	case 0x00F7, 0xF0B8:
		return `\div `
	case 0x00B7, 0x22C5, 0x2022, 0xF0D7:
		return `\cdot `
	case 0x2212, 0x2013, 0x2014, 0xFF0D:
		return "-"
	case 0x2260, 0xF0B9:
		return `\neq `
	case 0x2264, 0x2A7D, 0xF0A3:
		return `\le `
	case 0x2265, 0x2A7E, 0xF0B3:
		return `\ge `
	case 0x2248, 0xF0BB:
		return `\approx `
	case 0x2261, 0xF0BA:
		return `\equiv `
	case 0x224C, 0x2245:
		return `\cong `
	case 0x223D, 0x223C:
		return `\sim `
	case 0x2220, 0xF0D0:
		return `\angle `
	case 0x25B3, 0x2206, 0x0394:
		return `\triangle `
	case 0x22A5, 0xF05E:
		return `\perp `
	case 0x2225, 0x2016:
		return `\parallel `
	case 0x2234, 0xF05C:
		return `\therefore `
	case 0x2235:
		return `\because `
	case 0x221E, 0xF0A5:
		return `\infty `
	case 0x03C0, 0xF070:
		return `\pi `
	case 0x03B1, 0xF061:
		return `\alpha `
	case 0x03B2, 0xF062:
		return `\beta `
	case 0x03B3, 0xF063:
		return `\gamma `
	case 0x03B8, 0xF071:
		return `\theta `
	case 0x03BC, 0xF06D:
		return `\mu `
	case 0x03C1, 0xF072:
		return `\rho `
	case 0x2208, 0xF0CE:
		return `\in `
	case 0x2192, 0xF0AE:
		return `\to `
	case 0xEF01, 0xEF02, 0xEF03, 0xEF04, 0xEF05, 0xEF08, 0x2009, 0x200A, 0x2002, 0x2003, 0x00A0:
		return " "
	case '{':
		return `\{`
	case '}':
		return `\}`
	}
	// Private Use Area in MathType Symbol font (0xF020..0xF07E) -> ASCII
	if code >= 0xF020 && code <= 0xF07E {
		ch := rune(code - 0xF000)
		return string(ch)
	}
	// Ignore other PUA control glyphs
	if code >= 0xE000 && code <= 0xF8FF {
		return ""
	}
	return string(rune(code))
}

func cleanMTEFLaTeX(s string) string {
	// Collapse multiple spaces and fix ^{\circ}C -> ^{\circ}\text{C}
	s = strings.ReplaceAll(s, `^{\circ}C`, `^{\circ}\text{C}`)
	s = strings.ReplaceAll(s, "℃", `^{\circ}\text{C}`)
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return strings.TrimSpace(s)
}
