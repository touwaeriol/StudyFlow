package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// DocxParagraph represents a parsed paragraph or table row from word/document.xml
// with Office Math (<m:oMath>) converted to $...$ LaTeX and embedded media tracked.
type DocxParagraph struct {
	Index      int      `json:"index"`
	Text       string   `json:"text"`
	MediaFiles []string `json:"media_files,omitempty"`
}

// DocxDocument holds the full parsed representation of a .docx file.
type DocxDocument struct {
	FileName   string            `json:"file_name"`
	Paragraphs []DocxParagraph   `json:"paragraphs"`
	MediaSizes map[string]uint64 `json:"media_sizes,omitempty"`
}

type xmlNode struct {
	XMLName  xml.Name
	Attrs    []xml.Attr
	Chardata string
	Children []*xmlNode
}

func parseXMLTree(r io.Reader) (*xmlNode, error) {
	dec := xml.NewDecoder(r)
	root := &xmlNode{}
	stack := []*xmlNode{root}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &xmlNode{
				XMLName: t.Name,
				Attrs:   t.Attr,
			}
			parent := stack[len(stack)-1]
			parent.Children = append(parent.Children, n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			parent := stack[len(stack)-1]
			parent.Chardata += string(t)
		}
	}
	if len(root.Children) == 0 {
		return root, nil
	}
	return root.Children[0], nil
}

func (n *xmlNode) attr(local string) string {
	for _, a := range n.Attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func (n *xmlNode) child(local string) *xmlNode {
	for _, c := range n.Children {
		if c.XMLName.Local == local {
			return c
		}
	}
	return nil
}

func (n *xmlNode) children(local string) []*xmlNode {
	var out []*xmlNode
	for _, c := range n.Children {
		if c.XMLName.Local == local {
			out = append(out, c)
		}
	}
	return out
}

// ParseDocxFile reads a .docx archive, resolves media relationships, and converts
// paragraphs, tables, superscripts/subscripts, and <m:oMath> expressions into clean text + LaTeX.
func ParseDocxFile(docxPath string) (*DocxDocument, error) {
	zr, err := zip.OpenReader(docxPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	rels := make(map[string]string)
	mediaSizes := make(map[string]uint64)
	oleLatex := make(map[string]string)
	var docBytes []byte

	for _, f := range zr.File {
		switch {
		case f.Name == "word/_rels/document.xml.rels":
			rc, err := f.Open()
			if err == nil {
				b, _ := io.ReadAll(rc)
				rc.Close()
				parseDocxRels(b, rels)
			}
		case f.Name == "word/document.xml":
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			docBytes, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return nil, err
			}
		case strings.HasPrefix(f.Name, "word/embeddings/") && strings.HasSuffix(strings.ToLower(f.Name), ".bin"):
			rc, err := f.Open()
			if err == nil {
				b, _ := io.ReadAll(rc)
				rc.Close()
				if latex, err := ParseOLEEquationNative(b); err == nil && latex != "" {
					oleLatex[f.Name] = latex
				}
			}
		case strings.HasPrefix(f.Name, "word/media/"):
			mediaSizes[f.Name] = f.UncompressedSize64
		}
	}

	if len(docBytes) == 0 {
		return nil, fmt.Errorf("word/document.xml not found in %s", docxPath)
	}

	root, err := parseXMLTree(bytes.NewReader(docBytes))
	if err != nil {
		return nil, err
	}

	doc := &DocxDocument{
		FileName:   filepath.Base(docxPath),
		MediaSizes: mediaSizes,
	}

	body := root.child("body")
	if body == nil {
		body = root
	}

	idx := 0
	var walkBlocks func(container *xmlNode)
	walkBlocks = func(container *xmlNode) {
		for _, ch := range container.Children {
			switch ch.XMLName.Local {
			case "p":
				text, media := renderParagraph(ch, rels, oleLatex)
				text = strings.TrimSpace(text)
				if text != "" || len(media) > 0 {
					idx++
					doc.Paragraphs = append(doc.Paragraphs, DocxParagraph{
						Index:      idx,
						Text:       text,
						MediaFiles: media,
					})
				}
			case "tbl":
				for _, tr := range ch.children("tr") {
					var cells []string
					var rowMedia []string
					for _, tc := range tr.children("tc") {
						var cellParts []string
						for _, p := range tc.children("p") {
							pt, pm := renderParagraph(p, rels, oleLatex)
							pt = strings.TrimSpace(pt)
							if pt != "" {
								cellParts = append(cellParts, pt)
							}
							rowMedia = appendUnique(rowMedia, pm...)
						}
						cells = append(cells, strings.Join(cellParts, " "))
					}
					rowText := strings.TrimSpace(strings.Join(cells, " | "))
					if rowText != "" || len(rowMedia) > 0 {
						idx++
						doc.Paragraphs = append(doc.Paragraphs, DocxParagraph{
							Index:      idx,
							Text:       "[TABLE] " + rowText,
							MediaFiles: rowMedia,
						})
					}
				}
			case "sdt":
				if sdtContent := ch.child("sdtContent"); sdtContent != nil {
					walkBlocks(sdtContent)
				}
			}
		}
	}
	walkBlocks(body)
	return doc, nil
}

func parseDocxRels(b []byte, rels map[string]string) {
	root, err := parseXMLTree(bytes.NewReader(b))
	if err != nil {
		return
	}
	for _, r := range root.Children {
		if r.XMLName.Local == "Relationship" {
			id := r.attr("Id")
			target := r.attr("Target")
			if id != "" && target != "" {
				clean := path.Clean("word/" + strings.TrimPrefix(target, "/"))
				rels[id] = clean
			}
		}
	}
}

func renderParagraph(p *xmlNode, rels map[string]string, oleLatex map[string]string) (string, []string) {
	var sb strings.Builder
	var media []string

	var walk func(n *xmlNode)
	walk = func(n *xmlNode) {
		for _, ch := range n.Children {
			switch ch.XMLName.Local {
			case "r":
				txt, m := renderWordRun(ch, rels, oleLatex)
				sb.WriteString(txt)
				media = appendUnique(media, m...)
			case "oMathPara":
				var parts []string
				for _, om := range ch.children("oMath") {
					latex := strings.TrimSpace(renderOMathChildren(om))
					if latex != "" {
						parts = append(parts, "$"+latex+"$")
					}
				}
				sb.WriteString(strings.Join(parts, " "))
			case "oMath":
				latex := strings.TrimSpace(renderOMathChildren(ch))
				if latex != "" {
					sb.WriteString("$" + latex + "$")
				}
			case "hyperlink", "smartTag", "ins", "fldSimple":
				walk(ch)
			case "sdt":
				if sc := ch.child("sdtContent"); sc != nil {
					walk(sc)
				}
			}
		}
	}
	walk(p)
	return sb.String(), media
}

func renderWordRun(r *xmlNode, rels map[string]string, oleLatex map[string]string) (string, []string) {
	vertAlign := ""
	isUnderline := false
	if rPr := r.child("rPr"); rPr != nil {
		if va := rPr.child("vertAlign"); va != nil {
			vertAlign = va.attr("val")
		}
		if u := rPr.child("u"); u != nil {
			val := u.attr("val")
			if val != "" && val != "none" {
				isUnderline = true
			}
		}
	}

	var sb strings.Builder
	var media []string

	var findOLELatex func(n *xmlNode) string
	findOLELatex = func(n *xmlNode) string {
		if n.XMLName.Local == "OLEObject" {
			for _, a := range n.Attrs {
				if a.Name.Local == "id" && strings.HasPrefix(a.Value, "rId") {
					if target, ok := rels[a.Value]; ok {
						if ltx, ok2 := oleLatex[target]; ok2 {
							return ltx
						}
					}
				}
			}
		}
		for _, c := range n.Children {
			if ltx := findOLELatex(c); ltx != "" {
				return ltx
			}
		}
		return ""
	}

	var scanMedia func(n *xmlNode)
	scanMedia = func(n *xmlNode) {
		for _, a := range n.Attrs {
			if (a.Name.Local == "embed" || a.Name.Local == "id") && strings.HasPrefix(a.Value, "rId") {
				if target, ok := rels[a.Value]; ok && strings.HasPrefix(target, "word/media/") {
					media = appendUnique(media, target)
				}
			}
		}
		for _, c := range n.Children {
			scanMedia(c)
		}
	}

	for _, ch := range r.Children {
		switch ch.XMLName.Local {
		case "t":
			sb.WriteString(ch.Chardata)
		case "tab":
			sb.WriteString(" ")
		case "br", "cr":
			sb.WriteString("\n")
		case "object":
			if ltx := findOLELatex(ch); ltx != "" {
				sb.WriteString("$" + ltx + "$")
			} else {
				scanMedia(ch)
			}
		case "drawing", "pict":
			scanMedia(ch)
		}
	}

	txt := sb.String()
	if txt != "" {
		switch vertAlign {
		case "superscript":
			t := strings.TrimSpace(txt)
			if t != "" {
				return fmt.Sprintf("$^{%s}$", t), media
			}
		case "subscript":
			t := strings.TrimSpace(txt)
			if t != "" {
				return fmt.Sprintf("$_{%s}$", t), media
			}
		}
		if isUnderline && strings.TrimSpace(txt) == "" {
			return "____", media
		}
	}
	return txt, media
}

func renderOMathChildren(container *xmlNode) string {
	var sb strings.Builder
	for _, ch := range container.Children {
		sb.WriteString(renderOMathNode(ch))
	}
	return sb.String()
}

func renderOMathNode(n *xmlNode) string {
	if n == nil {
		return ""
	}
	switch n.XMLName.Local {
	case "r":
		var sb strings.Builder
		for _, c := range n.Children {
			if c.XMLName.Local == "t" {
				sb.WriteString(normalizeMathText(c.Chardata))
			}
		}
		return sb.String()
	case "f":
		num := strings.TrimSpace(renderOMathSub(n, "num"))
		den := strings.TrimSpace(renderOMathSub(n, "den"))
		return fmt.Sprintf(`\frac{%s}{%s}`, num, den)
	case "sSup":
		base := wrapMathAtom(strings.TrimSpace(renderOMathSub(n, "e")))
		sup := strings.TrimSpace(renderOMathSub(n, "sup"))
		return fmt.Sprintf(`%s^{%s}`, base, sup)
	case "sSub":
		base := wrapMathAtom(strings.TrimSpace(renderOMathSub(n, "e")))
		sub := strings.TrimSpace(renderOMathSub(n, "sub"))
		return fmt.Sprintf(`%s_{%s}`, base, sub)
	case "sSubSup":
		base := wrapMathAtom(strings.TrimSpace(renderOMathSub(n, "e")))
		sub := strings.TrimSpace(renderOMathSub(n, "sub"))
		sup := strings.TrimSpace(renderOMathSub(n, "sup"))
		return fmt.Sprintf(`%s_{%s}^{%s}`, base, sub, sup)
	case "rad":
		deg := strings.TrimSpace(renderOMathSub(n, "deg"))
		radE := strings.TrimSpace(renderOMathSub(n, "e"))
		if deg != "" {
			return fmt.Sprintf(`\sqrt[%s]{%s}`, deg, radE)
		}
		return fmt.Sprintf(`\sqrt{%s}`, radE)
	case "d":
		begChr := "("
		endChr := ")"
		sepChr := ","
		if dPr := n.child("dPr"); dPr != nil {
			if bc := dPr.child("begChr"); bc != nil {
				begChr = bc.attr("val")
			}
			if ec := dPr.child("endChr"); ec != nil {
				endChr = ec.attr("val")
			}
			if sc := dPr.child("sepChr"); sc != nil {
				if v := sc.attr("val"); v != "" {
					sepChr = v
				}
			}
		}
		eNodes := n.children("e")
		var parts []string
		for _, e := range eNodes {
			parts = append(parts, strings.TrimSpace(renderOMathChildren(e)))
		}
		if begChr == "{" && endChr == "" {
			// System of equations (either multiple <m:e> or single <m:e> containing eqArr)
			if len(parts) > 1 {
				return `\begin{cases} ` + strings.Join(parts, ` \\ `) + ` \end{cases}`
			}
			if len(parts) == 1 && strings.Contains(parts[0], `\\`) {
				return `\begin{cases} ` + parts[0] + ` \end{cases}`
			}
			return `\{` + strings.Join(parts, sepChr)
		}
		return escapeDelim(begChr, true) + strings.Join(parts, sepChr) + escapeDelim(endChr, false)
	case "eqArr":
		var rows []string
		for _, e := range n.children("e") {
			rows = append(rows, strings.TrimSpace(renderOMathChildren(e)))
		}
		return strings.Join(rows, ` \\ `)
	case "bar":
		return fmt.Sprintf(`\overline{%s}`, strings.TrimSpace(renderOMathSub(n, "e")))
	case "acc":
		return fmt.Sprintf(`\hat{%s}`, strings.TrimSpace(renderOMathSub(n, "e")))
	case "box", "borderBox", "groupChr", "phant", "e":
		return renderOMathChildren(n)
	case "nary":
		chr := `\sum`
		if nPr := n.child("naryPr"); nPr != nil {
			if c := nPr.child("chr"); c != nil && c.attr("val") != "" {
				chr = normalizeMathText(c.attr("val"))
			}
		}
		sub := strings.TrimSpace(renderOMathSub(n, "sub"))
		sup := strings.TrimSpace(renderOMathSub(n, "sup"))
		body := strings.TrimSpace(renderOMathSub(n, "e"))
		res := chr
		if sub != "" {
			res += "_{" + sub + "}"
		}
		if sup != "" {
			res += "^{" + sup + "}"
		}
		return res + " " + body
	case "m":
		var rows []string
		for _, mr := range n.children("mr") {
			var cols []string
			for _, e := range mr.children("e") {
				cols = append(cols, strings.TrimSpace(renderOMathChildren(e)))
			}
			rows = append(rows, strings.Join(cols, " & "))
		}
		return `\begin{pmatrix} ` + strings.Join(rows, ` \\ `) + ` \end{pmatrix}`
	case "func":
		fn := strings.TrimSpace(renderOMathSub(n, "fName"))
		arg := strings.TrimSpace(renderOMathSub(n, "e"))
		return fn + "(" + arg + ")"
	case "limLow":
		base := strings.TrimSpace(renderOMathSub(n, "e"))
		lim := strings.TrimSpace(renderOMathSub(n, "lim"))
		return fmt.Sprintf(`%s_{%s}`, base, lim)
	case "limUpp":
		base := strings.TrimSpace(renderOMathSub(n, "e"))
		lim := strings.TrimSpace(renderOMathSub(n, "lim"))
		return fmt.Sprintf(`%s^{%s}`, base, lim)
	case "sPre":
		sub := strings.TrimSpace(renderOMathSub(n, "sub"))
		sup := strings.TrimSpace(renderOMathSub(n, "sup"))
		base := strings.TrimSpace(renderOMathSub(n, "e"))
		return fmt.Sprintf(`{}^{%s}_{%s}%s`, sup, sub, base)
	default:
		if strings.HasSuffix(n.XMLName.Local, "Pr") {
			return ""
		}
		return renderOMathChildren(n)
	}
}

func renderOMathSub(parent *xmlNode, childName string) string {
	c := parent.child(childName)
	if c == nil {
		return ""
	}
	return renderOMathChildren(c)
}

func wrapMathAtom(s string) string {
	if len(s) <= 1 {
		return s
	}
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		return s
	}
	if strings.HasPrefix(s, `\`) && !strings.ContainsAny(s, " +-=") {
		return "{" + s + "}"
	}
	if strings.ContainsAny(s, "+-=/ ") {
		return "{" + s + "}"
	}
	return s
}

func escapeDelim(d string, isOpen bool) string {
	switch d {
	case "{":
		return `\{`
	case "}":
		return `\}`
	case "|":
		return `|`
	case "":
		return ""
	case "(":
		return "("
	case ")":
		return ")"
	case "[":
		return "["
	case "]":
		return "]"
	default:
		_ = isOpen
		return normalizeMathText(d)
	}
}

var mathSymbolReplacer = strings.NewReplacer(
	"≠", `\neq `,
	"≤", `\le `,
	"≥", `\ge `,
	"±", `\pm `,
	"×", `\times `,
	"÷", `\div `,
	"·", `\cdot `,
	"•", `\cdot `,
	"△", `\triangle `,
	"∠", `\angle `,
	"⊥", `\perp `,
	"∥", `\parallel `,
	"≌", `\cong `,
	"∽", `\sim `,
	"℃", `^{\circ}\text{C}`,
	"°C", `^{\circ}\text{C}`,
	"°", `^{\circ}`,
	"π", `\pi `,
	"α", `\alpha `,
	"β", `\beta `,
	"γ", `\gamma `,
	"ρ", `\rho `,
	"μ", `\mu `,
	"∞", `\infty `,
	"−", "-",
	"﹣", "-",
)

func normalizeMathText(s string) string {
	return mathSymbolReplacer.Replace(s)
}

// ExtractDocxMedia copies a specific word/media/* entry from a .docx zip to destPath
// if it is a clean PNG/JPG/GIF image (verifying magic bytes so corrupt/WMF/EMF files are rejected).
func ExtractDocxMedia(docxPath, internalMediaPath, destPath string) error {
	zr, err := zip.OpenReader(docxPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	for _, f := range zr.File {
		if f.Name == internalMediaPath {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				return err
			}
			if !isValidWebImage(data) {
				return fmt.Errorf("unsupported or non-web image format for %s", internalMediaPath)
			}
			if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
				return err
			}
			return os.WriteFile(destPath, data, 0o644)
		}
	}
	return fmt.Errorf("media %s not found in %s", internalMediaPath, docxPath)
}

func isValidWebImage(b []byte) bool {
	if len(b) < 16 {
		return false
	}
	// PNG magic: 89 50 4E 47 0D 0A 1A 0A
	if bytes.HasPrefix(b, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}) {
		return true
	}
	// JPEG magic: FF D8 FF
	if bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}) {
		return true
	}
	// GIF magic: GIF87a or GIF89a
	if bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a")) {
		return true
	}
	return false
}

func appendUnique(dst []string, items ...string) []string {
	for _, it := range items {
		exists := false
		for _, cur := range dst {
			if cur == it {
				exists = true
				break
			}
		}
		if !exists {
			dst = append(dst, it)
		}
	}
	return dst
}
