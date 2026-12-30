package agent

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
)

const (
	MaxUploadFileBytes        = 25 * 1024 * 1024 // 25 MB
	MaxSidecarExtractedRunes  = 30000
	MaxResponseExtractedRunes = 6000
	MaxPromptDocContextRunes  = 16000
	MaxVisionImagesPerTurn    = 4
)

type AttachmentSidecarMeta struct {
	DTO                   dto.AgentAttachmentDTO `json:"dto"`
	DiskPath              string                 `json:"disk_path"`
	FullExtractedText     string                 `json:"full_extracted_text"`
	PreviewImageDiskPaths []string               `json:"preview_image_disk_paths"`
	PreviewImageMimeTypes []string               `json:"preview_image_mime_types"`
	CreatedAt             string                 `json:"created_at"`
}

type VisionImageInput struct {
	Name       string
	MimeType   string
	Base64Data string
	PublicURL  string
}

func ResolveUploadRootDir(cfgUploadDir string) string {
	for _, d := range []string{cfgUploadDir, "./uploads", "./backend/uploads", "../backend/uploads"} {
		if strings.TrimSpace(d) == "" {
			continue
		}
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			return d
		}
	}
	if strings.TrimSpace(cfgUploadDir) == "" {
		cfgUploadDir = "./uploads"
	}
	_ = os.MkdirAll(cfgUploadDir, 0o755)
	return cfgUploadDir
}

func newAttachmentID() string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	return fmt.Sprintf("att_%d_%s", time.Now().Unix(), hex.EncodeToString(b))
}

var safeIDRegex = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func sanitizeExtension(origName, detectedMime string) string {
	ext := strings.ToLower(strings.TrimSpace(filepath.Ext(origName)))
	if len(ext) > 12 {
		ext = ""
	}
	for _, r := range ext {
		if r != '.' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			ext = ""
			break
		}
	}
	if ext != "" {
		return ext
	}
	switch {
	case strings.Contains(detectedMime, "image/png"):
		return ".png"
	case strings.Contains(detectedMime, "image/jpeg"):
		return ".jpg"
	case strings.Contains(detectedMime, "image/webp"):
		return ".webp"
	case strings.Contains(detectedMime, "image/gif"):
		return ".gif"
	case strings.Contains(detectedMime, "application/pdf"):
		return ".pdf"
	case strings.Contains(detectedMime, "text/plain"):
		return ".txt"
	default:
		return ".bin"
	}
}

func isImageExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
		return true
	default:
		return false
	}
}

func isPlainTextExt(ext string) bool {
	switch ext {
	case ".txt", ".md", ".markdown", ".csv", ".tsv", ".json", ".yaml", ".yml",
		".html", ".htm", ".xml", ".tex", ".py", ".go", ".js", ".ts", ".vue", ".sql", ".log", ".ini":
		return true
	default:
		return false
	}
}

func normalizeImageMime(ext, sniffed string) string {
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".bmp":
		return "image/bmp"
	}
	if strings.HasPrefix(sniffed, "image/") {
		return strings.Split(sniffed, ";")[0]
	}
	return "image/png"
}

func ProcessUploadedFile(ctx context.Context, uploadRoot, origFilename, headerMime string, content []byte) (dto.AgentAttachmentDTO, error) {
	if len(content) == 0 {
		return dto.AgentAttachmentDTO{}, fmt.Errorf("上传文件《%s》为空", origFilename)
	}
	if len(content) > MaxUploadFileBytes {
		return dto.AgentAttachmentDTO{}, fmt.Errorf("文件《%s》超过 25MB 大小限制", origFilename)
	}

	sniffed := http.DetectContentType(content)
	ext := sanitizeExtension(origFilename, sniffed)
	attID := newAttachmentID()
	dayFolder := time.Now().Format("20060102")
	dayDir := filepath.Join(uploadRoot, "chat_files", dayFolder)
	if err := os.MkdirAll(dayDir, 0o755); err != nil {
		return dto.AgentAttachmentDTO{}, fmt.Errorf("创建上传目录失败: %w", err)
	}

	storedFileName := attID + ext
	diskPath := filepath.Join(dayDir, storedFileName)
	if err := os.WriteFile(diskPath, content, 0o644); err != nil {
		return dto.AgentAttachmentDTO{}, fmt.Errorf("保存上传文件失败: %w", err)
	}
	publicURL := fmt.Sprintf("/uploads/chat_files/%s/%s", dayFolder, storedFileName)

	cleanName := strings.TrimSpace(filepath.Base(origFilename))
	if cleanName == "" || cleanName == "." {
		cleanName = storedFileName
	}

	attDTO := dto.AgentAttachmentDTO{
		ID:            attID,
		Name:          cleanName,
		Ext:           ext,
		SizeBytes:     int64(len(content)),
		URL:           publicURL,
		PreviewImages: []string{},
	}

	var fullText string
	var previewDisks []string
	var previewMimes []string

	switch {
	case isImageExt(ext):
		attDTO.Kind = "image"
		attDTO.MimeType = normalizeImageMime(ext, sniffed)
		attDTO.ParseStatus = "ready"
		w, h := detectImageDimensions(content)
		if w > 0 && h > 0 {
			attDTO.ParseSummary = fmt.Sprintf("高清图片 (%d×%d) · 已接入 AI 视觉识别", w, h)
		} else {
			attDTO.ParseSummary = "图片上传成功 · 已接入 AI 视觉识别"
		}

	case ext == ".docx":
		attDTO.Kind = "document"
		attDTO.MimeType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		txt, figs, figDisks, figMimes, err := parseDocxContent(content, dayDir, dayFolder, attID)
		if err != nil {
			attDTO.ParseStatus = "partial"
			attDTO.ParseSummary = "Word 文档已保存（结构特殊，部分文本提取受限）"
		} else {
			fullText = txt
			attDTO.PreviewImages = figs
			previewDisks = figDisks
			previewMimes = figMimes
			attDTO.ParseStatus = "parsed"
			runeCnt := len([]rune(fullText))
			if len(figs) > 0 {
				attDTO.ParseSummary = fmt.Sprintf("Word 真题解析完成 · 提取 %d 字（含公式与 %d 张插图接入视觉）", runeCnt, len(figs))
			} else {
				attDTO.ParseSummary = fmt.Sprintf("Word 文档解析完成 · 提取 %d 字（含 OMML 公式转 LaTeX）", runeCnt)
			}
		}

	case ext == ".pdf":
		attDTO.Kind = "document"
		attDTO.MimeType = "application/pdf"
		txt, figs, figDisks, figMimes := parsePDFContent(ctx, diskPath, content, dayDir, dayFolder, attID)
		fullText = txt
		attDTO.PreviewImages = figs
		previewDisks = figDisks
		previewMimes = figMimes
		runeCnt := len([]rune(fullText))
		switch {
		case runeCnt >= 150 && len(figs) > 0:
			attDTO.ParseStatus = "parsed"
			attDTO.ParseSummary = fmt.Sprintf("PDF 解析完成 · 提取 %d 字 + %d 页高清图接入 AI 视觉", runeCnt, len(figs))
		case runeCnt > 0:
			attDTO.ParseStatus = "parsed"
			attDTO.ParseSummary = fmt.Sprintf("PDF 文本解析完成 · 提取 %d 字", runeCnt)
		case len(figs) > 0:
			attDTO.ParseStatus = "vision_ready"
			attDTO.ParseSummary = fmt.Sprintf("扫描版 PDF · 已渲染前 %d 页接入 AI 视觉识别", len(figs))
		default:
			attDTO.ParseStatus = "stored"
			attDTO.ParseSummary = "PDF 已上传保存（扫描图像版，容器环境将自动渲染页图识别）"
		}

	case ext == ".xlsx":
		attDTO.Kind = "document"
		attDTO.MimeType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		txt, sheetCnt, err := parseXlsxContent(content)
		if err != nil {
			attDTO.ParseStatus = "partial"
			attDTO.ParseSummary = "Excel 表格已保存（解析部分工作表受限）"
		} else {
			fullText = txt
			attDTO.ParseStatus = "parsed"
			attDTO.ParseSummary = fmt.Sprintf("Excel 表格解析完成 · %d 个工作表（共 %d 字）", sheetCnt, len([]rune(fullText)))
		}

	case isPlainTextExt(ext) || strings.HasPrefix(sniffed, "text/") || strings.Contains(headerMime, "json") || strings.Contains(headerMime, "csv"):
		attDTO.Kind = "document"
		attDTO.MimeType = firstNonEmptyStr(strings.Split(headerMime, ";")[0], strings.Split(sniffed, ";")[0], "text/plain")
		fullText = strings.TrimSpace(decodeSmartText(content))
		attDTO.ParseStatus = "parsed"
		attDTO.ParseSummary = fmt.Sprintf("文本/数据解析完成 · 提取 %d 字", len([]rune(fullText)))

	default:
		attDTO.Kind = "document"
		attDTO.MimeType = firstNonEmptyStr(strings.Split(headerMime, ";")[0], strings.Split(sniffed, ";")[0], "application/octet-stream")
		attDTO.ParseStatus = "stored"
		attDTO.ParseSummary = "文件已上传保存（二进制格式，建议转换为 PDF/DOCX/图片以获得深度解析）"
	}

	fullText = TruncateRunes(strings.TrimSpace(fullText), MaxSidecarExtractedRunes)
	if fullText != "" {
		attDTO.ExtractedText = TruncateRunes(fullText, MaxResponseExtractedRunes)
	}

	meta := AttachmentSidecarMeta{
		DTO:                   attDTO,
		DiskPath:              diskPath,
		FullExtractedText:     fullText,
		PreviewImageDiskPaths: previewDisks,
		PreviewImageMimeTypes: previewMimes,
		CreatedAt:             time.Now().Format(time.RFC3339),
	}
	if metaBytes, err := json.MarshalIndent(meta, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(dayDir, attID+".meta.json"), metaBytes, 0o644)
	}

	return attDTO, nil
}

func ResolveTurnAttachments(uploadRoot string, reqAtts []dto.AgentAttachmentDTO) (
	hydrated []dto.AgentAttachmentDTO,
	docContext string,
	visionImages []VisionImageInput,
	imageURLs []string,
) {
	hydrated = make([]dto.AgentAttachmentDTO, 0, len(reqAtts))
	visionImages = make([]VisionImageInput, 0, MaxVisionImagesPerTurn)
	imageURLs = make([]string, 0, MaxVisionImagesPerTurn)
	seenImgURL := map[string]bool{}

	if len(reqAtts) == 0 {
		return hydrated, "", visionImages, imageURLs
	}

	var docBuilder strings.Builder
	remainingRunes := MaxPromptDocContextRunes

	addVisionFile := func(name, diskPath, mimeType, pubURL string) {
		if pubURL != "" && !seenImgURL[pubURL] {
			seenImgURL[pubURL] = true
			imageURLs = append(imageURLs, pubURL)
		}
		if len(visionImages) >= MaxVisionImagesPerTurn || diskPath == "" {
			return
		}
		raw, err := os.ReadFile(diskPath)
		if err != nil || len(raw) == 0 || len(raw) > 15*1024*1024 {
			return
		}
		ext := strings.ToLower(filepath.Ext(diskPath))
		normMime := normalizeImageMime(ext, http.DetectContentType(raw))
		if mimeType != "" && strings.HasPrefix(mimeType, "image/") && mimeType != "image/jpg" {
			normMime = mimeType
		}
		visionImages = append(visionImages, VisionImageInput{
			Name:       name,
			MimeType:   normMime,
			Base64Data: base64.StdEncoding.EncodeToString(raw),
			PublicURL:  pubURL,
		})
	}

	for _, inAtt := range reqAtts {
		meta := loadSidecarMeta(uploadRoot, inAtt)
		if meta != nil {
			itemDTO := meta.DTO
			if itemDTO.ExtractedText == "" && meta.FullExtractedText != "" {
				itemDTO.ExtractedText = TruncateRunes(meta.FullExtractedText, MaxResponseExtractedRunes)
			}
			hydrated = append(hydrated, itemDTO)

			if itemDTO.Kind == "image" {
				addVisionFile(itemDTO.Name, meta.DiskPath, itemDTO.MimeType, itemDTO.URL)
			} else {
				textToUse := strings.TrimSpace(meta.FullExtractedText)
				if textToUse == "" {
					textToUse = strings.TrimSpace(inAtt.ExtractedText)
				}
				if textToUse != "" && remainingRunes > 200 {
					chunk := TruncateRunes(textToUse, remainingRunes)
					docBuilder.WriteString(fmt.Sprintf("\n\n---\n【上传文件《%s》(%s) 解析内容】：\n%s\n", itemDTO.Name, itemDTO.ParseSummary, chunk))
					remainingRunes -= len([]rune(chunk))
				}
				for i, pDisk := range meta.PreviewImageDiskPaths {
					pURL := ""
					if i < len(itemDTO.PreviewImages) {
						pURL = itemDTO.PreviewImages[i]
					}
					pMime := "image/png"
					if i < len(meta.PreviewImageMimeTypes) && meta.PreviewImageMimeTypes[i] != "" {
						pMime = meta.PreviewImageMimeTypes[i]
					}
					addVisionFile(fmt.Sprintf("%s-图%d", itemDTO.Name, i+1), pDisk, pMime, pURL)
				}
			}
			continue
		}

		// Fallback if no sidecar meta found (e.g., external or pre-existing /uploads/... reference)
		hydrated = append(hydrated, inAtt)
		if inAtt.Kind == "image" && strings.HasPrefix(inAtt.URL, "/uploads/") {
			if diskP, ok := safeUploadURLToDisk(uploadRoot, inAtt.URL); ok {
				addVisionFile(inAtt.Name, diskP, inAtt.MimeType, inAtt.URL)
			}
		} else if txt := strings.TrimSpace(inAtt.ExtractedText); txt != "" && remainingRunes > 200 {
			chunk := TruncateRunes(txt, remainingRunes)
			docBuilder.WriteString(fmt.Sprintf("\n\n---\n【上传文件《%s》解析内容】：\n%s\n", inAtt.Name, chunk))
			remainingRunes -= len([]rune(chunk))
		}
	}

	return hydrated, docBuilder.String(), visionImages, imageURLs
}

func loadSidecarMeta(uploadRoot string, att dto.AgentAttachmentDTO) *AttachmentSidecarMeta {
	id := strings.TrimSpace(att.ID)
	if id != "" && safeIDRegex.MatchString(id) {
		// Derive date folder from URL if available: /uploads/chat_files/20261230/att_xxx.ext
		if strings.HasPrefix(att.URL, "/uploads/chat_files/") {
			rel := strings.TrimPrefix(att.URL, "/uploads/chat_files/")
			parts := strings.Split(rel, "/")
			if len(parts) >= 2 && safeIDRegex.MatchString(parts[0]) {
				metaPath := filepath.Join(uploadRoot, "chat_files", parts[0], id+".meta.json")
				if raw, err := os.ReadFile(metaPath); err == nil {
					var m AttachmentSidecarMeta
					if json.Unmarshal(raw, &m) == nil {
						return &m
					}
				}
			}
		}
		// Fallback search across chat_files/*/<id>.meta.json
		matches, _ := filepath.Glob(filepath.Join(uploadRoot, "chat_files", "*", id+".meta.json"))
		if len(matches) > 0 {
			if raw, err := os.ReadFile(matches[0]); err == nil {
				var m AttachmentSidecarMeta
				if json.Unmarshal(raw, &m) == nil {
					return &m
				}
			}
		}
	}
	return nil
}

func safeUploadURLToDisk(uploadRoot, pubURL string) (string, bool) {
	if !strings.HasPrefix(pubURL, "/uploads/") {
		return "", false
	}
	rel := strings.TrimPrefix(pubURL, "/uploads/")
	absRoot, err := filepath.Abs(uploadRoot)
	if err != nil {
		return "", false
	}
	candidate, err := filepath.Abs(filepath.Join(absRoot, filepath.FromSlash(rel)))
	if err != nil {
		return "", false
	}
	if !strings.HasPrefix(strings.ToLower(candidate), strings.ToLower(absRoot)+string(filepath.Separator)) {
		return "", false
	}
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate, true
	}
	return "", false
}

func detectImageDimensions(raw []byte) (int, int) {
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
		return cfg.Width, cfg.Height
	}
	// Minimal WebP VP8X/VP8 header check
	if len(raw) >= 30 && string(raw[0:4]) == "RIFF" && string(raw[8:12]) == "WEBP" {
		chunk := string(raw[12:16])
		switch chunk {
		case "VP8X":
			w := 1 + (int(raw[24]) | int(raw[25])<<8 | int(raw[26])<<16)
			h := 1 + (int(raw[27]) | int(raw[28])<<8 | int(raw[29])<<16)
			return w, h
		case "VP8 ":
			if raw[23] == 0x9d && raw[24] == 0x01 && raw[25] == 0x2a {
				w := int(binary.LittleEndian.Uint16(raw[26:28]) & 0x3fff)
				h := int(binary.LittleEndian.Uint16(raw[28:30]) & 0x3fff)
				return w, h
			}
		}
	}
	// Minimal BMP header check
	if len(raw) >= 26 && raw[0] == 'B' && raw[1] == 'M' {
		w := int(int32(binary.LittleEndian.Uint32(raw[18:22])))
		h := int(int32(binary.LittleEndian.Uint32(raw[22:26])))
		if h < 0 {
			h = -h
		}
		if w > 0 && h > 0 {
			return w, h
		}
	}
	return 0, 0
}

// ==================== Pure-Go Word (.docx) + OMML Math -> LaTeX + Embedded Figure Parser ====================

type xmlTreeNode struct {
	Local    string
	Attrs    map[string]string
	Text     string
	Children []*xmlTreeNode
}

func parseXMLTree(r io.Reader) (*xmlTreeNode, error) {
	dec := xml.NewDecoder(r)
	root := &xmlTreeNode{Local: "root"}
	stack := []*xmlTreeNode{root}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return root, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			attrs := make(map[string]string, len(t.Attr))
			for _, a := range t.Attr {
				attrs[a.Name.Local] = a.Value
			}
			node := &xmlTreeNode{
				Local: t.Name.Local,
				Attrs: attrs,
			}
			parent := stack[len(stack)-1]
			parent.Children = append(parent.Children, node)
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		}
	}
	return root, nil
}

func findChildByLocal(n *xmlTreeNode, local string) *xmlTreeNode {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Local == local {
			return c
		}
	}
	return nil
}

func renderOMMLMath(n *xmlTreeNode) string {
	if n == nil {
		return ""
	}
	switch n.Local {
	case "t":
		return n.Text
	case "f": // fraction
		num := renderOMMLMath(findChildByLocal(n, "num"))
		den := renderOMMLMath(findChildByLocal(n, "den"))
		return fmt.Sprintf(`\frac{%s}{%s}`, num, den)
	case "sSup": // superscript
		base := renderOMMLMath(findChildByLocal(n, "e"))
		sup := renderOMMLMath(findChildByLocal(n, "sup"))
		return fmt.Sprintf(`%s^{%s}`, base, sup)
	case "sSub": // subscript
		base := renderOMMLMath(findChildByLocal(n, "e"))
		sub := renderOMMLMath(findChildByLocal(n, "sub"))
		return fmt.Sprintf(`%s_{%s}`, base, sub)
	case "sSubSup":
		base := renderOMMLMath(findChildByLocal(n, "e"))
		sub := renderOMMLMath(findChildByLocal(n, "sub"))
		sup := renderOMMLMath(findChildByLocal(n, "sup"))
		return fmt.Sprintf(`%s_{%s}^{%s}`, base, sub, sup)
	case "rad": // square / nth root
		deg := strings.TrimSpace(renderOMMLMath(findChildByLocal(n, "deg")))
		body := renderOMMLMath(findChildByLocal(n, "e"))
		if deg != "" {
			return fmt.Sprintf(`\sqrt[%s]{%s}`, deg, body)
		}
		return fmt.Sprintf(`\sqrt{%s}`, body)
	case "d": // delimiter (parentheses / brackets / abs)
		beg, end := "(", ")"
		if dPr := findChildByLocal(n, "dPr"); dPr != nil {
			if bc := findChildByLocal(dPr, "begChr"); bc != nil && bc.Attrs["val"] != "" {
				beg = bc.Attrs["val"]
			}
			if ec := findChildByLocal(dPr, "endChr"); ec != nil && ec.Attrs["val"] != "" {
				end = ec.Attrs["val"]
			}
		}
		parts := []string{}
		for _, c := range n.Children {
			if c.Local == "e" {
				parts = append(parts, renderOMMLMath(c))
			}
		}
		return beg + strings.Join(parts, ", ") + end
	case "eqArr": // system of equations
		rows := []string{}
		for _, c := range n.Children {
			if c.Local == "e" {
				rows = append(rows, renderOMMLMath(c))
			}
		}
		return `\begin{cases} ` + strings.Join(rows, ` \\ `) + ` \end{cases}`
	case "rPr", "ctrlPr", "fPr", "radPr", "sSupPr", "sSubPr", "dPr", "eqArrPr":
		return ""
	default:
		var b strings.Builder
		for _, c := range n.Children {
			b.WriteString(renderOMMLMath(c))
		}
		return b.String()
	}
}

func renderDocxNode(n *xmlTreeNode, out *strings.Builder) {
	if n == nil {
		return
	}
	switch n.Local {
	case "p":
		var pBuf strings.Builder
		for _, c := range n.Children {
			renderDocxNode(c, &pBuf)
		}
		line := strings.TrimSpace(pBuf.String())
		if line != "" {
			out.WriteString(line)
			out.WriteString("\n")
		}
	case "tbl":
		for _, row := range n.Children {
			if row.Local != "tr" {
				continue
			}
			cells := []string{}
			for _, cell := range row.Children {
				if cell.Local != "tc" {
					continue
				}
				var cBuf strings.Builder
				for _, cc := range cell.Children {
					renderDocxNode(cc, &cBuf)
				}
				cellText := strings.Join(strings.Fields(cBuf.String()), " ")
				cells = append(cells, cellText)
			}
			if len(cells) > 0 {
				out.WriteString("| " + strings.Join(cells, " | ") + " |\n")
			}
		}
		out.WriteString("\n")
	case "oMathPara":
		var mBuf strings.Builder
		for _, c := range n.Children {
			if c.Local == "oMath" {
				expr := strings.TrimSpace(renderOMMLMath(c))
				if expr != "" {
					mBuf.WriteString(" $" + expr + "$ ")
				}
			}
		}
		out.WriteString(mBuf.String())
	case "oMath":
		expr := strings.TrimSpace(renderOMMLMath(n))
		if expr != "" {
			out.WriteString(" $" + expr + "$ ")
		}
	case "t":
		out.WriteString(n.Text)
	case "tab":
		out.WriteString("\t")
	case "br", "cr":
		out.WriteString("\n")
	default:
		for _, c := range n.Children {
			renderDocxNode(c, out)
		}
	}
}

func parseDocxContent(raw []byte, dayDir, dayFolder, attID string) (string, []string, []string, []string, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", nil, nil, nil, err
	}

	var docText string
	type mediaEntry struct {
		file *zip.File
		ext  string
	}
	mediaFiles := []mediaEntry{}

	for _, f := range zr.File {
		nameLower := strings.ToLower(f.Name)
		if nameLower == "word/document.xml" {
			rc, oErr := f.Open()
			if oErr == nil {
				tree, _ := parseXMLTree(io.LimitReader(rc, 12*1024*1024))
				rc.Close()
				var b strings.Builder
				renderDocxNode(tree, &b)
				docText = strings.TrimSpace(b.String())
			}
		} else if strings.HasPrefix(nameLower, "word/media/") {
			mExt := strings.ToLower(filepath.Ext(nameLower))
			if (mExt == ".png" || mExt == ".jpg" || mExt == ".jpeg" || mExt == ".webp" || mExt == ".gif") && f.UncompressedSize64 > 512 && f.UncompressedSize64 < 6*1024*1024 {
				mediaFiles = append(mediaFiles, mediaEntry{file: f, ext: mExt})
			}
		}
	}

	previewURLs := []string{}
	previewDisks := []string{}
	previewMimes := []string{}

	for i := 0; i < len(mediaFiles) && i < 3; i++ {
		rc, oErr := mediaFiles[i].file.Open()
		if oErr != nil {
			continue
		}
		imgBytes, rErr := io.ReadAll(io.LimitReader(rc, 6*1024*1024))
		rc.Close()
		if rErr != nil || len(imgBytes) == 0 {
			continue
		}
		figName := fmt.Sprintf("%s_fig%d%s", attID, i+1, mediaFiles[i].ext)
		figDisk := filepath.Join(dayDir, figName)
		if os.WriteFile(figDisk, imgBytes, 0o644) == nil {
			previewURLs = append(previewURLs, fmt.Sprintf("/uploads/chat_files/%s/%s", dayFolder, figName))
			previewDisks = append(previewDisks, figDisk)
			previewMimes = append(previewMimes, normalizeImageMime(mediaFiles[i].ext, ""))
		}
	}

	return docText, previewURLs, previewDisks, previewMimes, nil
}

// ==================== PDF Text + Scanned Page Rasterization Parser ====================

func parsePDFContent(ctx context.Context, pdfDiskPath string, raw []byte, dayDir, dayFolder, attID string) (string, []string, []string, []string) {
	var extracted string

	// 1. Try poppler pdftotext if installed
	if bin, err := exec.LookPath("pdftotext"); err == nil {
		cmdCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		out, cErr := exec.CommandContext(cmdCtx, bin, "-layout", "-nopgbrk", pdfDiskPath, "-").Output()
		cancel()
		if cErr == nil && len(out) > 0 {
			extracted = strings.TrimSpace(decodeSmartText(out))
		}
	}

	// 2. Fallback to pure-Go PDF FlateDecode stream text extractor
	if len([]rune(extracted)) == 0 {
		extracted = strings.TrimSpace(extractPDFTextPureGo(raw))
	}

	// 3. Try poppler pdftoppm to rasterize first 3 pages into PNGs for AI Vision (essential for scanned PDFs & exam diagrams!)
	previewURLs := []string{}
	previewDisks := []string{}
	previewMimes := []string{}

	if bin, err := exec.LookPath("pdftoppm"); err == nil && (len([]rune(extracted)) < 150 || len(raw) < 8*1024*1024) {
		outPrefix := filepath.Join(dayDir, attID+"_page")
		cmdCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		_ = exec.CommandContext(cmdCtx, bin, "-png", "-r", "140", "-f", "1", "-l", "3", pdfDiskPath, outPrefix).Run()
		cancel()

		matches, _ := filepath.Glob(outPrefix + "-*.png")
		sort.Strings(matches)
		for i := 0; i < len(matches) && i < 3; i++ {
			baseName := filepath.Base(matches[i])
			previewURLs = append(previewURLs, fmt.Sprintf("/uploads/chat_files/%s/%s", dayFolder, baseName))
			previewDisks = append(previewDisks, matches[i])
			previewMimes = append(previewMimes, "image/png")
		}
	}

	return extracted, previewURLs, previewDisks, previewMimes
}

func extractPDFTextPureGo(raw []byte) string {
	var out strings.Builder
	pos := 0
	streamTag := []byte("stream")
	endStreamTag := []byte("endstream")

	for pos < len(raw) && out.Len() < 120000 {
		idx := bytes.Index(raw[pos:], streamTag)
		if idx < 0 {
			break
		}
		start := pos + idx + len(streamTag)
		// Avoid matching "endstream" as "stream"
		if pos+idx >= 3 && string(raw[pos+idx-3:pos+idx]) == "end" {
			pos = start
			continue
		}
		if start < len(raw) && raw[start] == '\r' {
			start++
		}
		if start < len(raw) && raw[start] == '\n' {
			start++
		}
		endIdx := bytes.Index(raw[start:], endStreamTag)
		if endIdx < 0 {
			break
		}
		chunk := raw[start : start+endIdx]
		pos = start + endIdx + len(endStreamTag)

		// Decompress zlib FlateDecode stream if compressed, else inspect raw stream
		streamData := chunk
		if zr, err := zlib.NewReader(bytes.NewReader(bytes.TrimSpace(chunk))); err == nil {
			if decomp, rErr := io.ReadAll(io.LimitReader(zr, 2*1024*1024)); rErr == nil && len(decomp) > 0 {
				streamData = decomp
			}
			zr.Close()
		}

		if bytes.Contains(streamData, []byte("BT")) {
			extractPDFContentStreamOperators(streamData, &out)
		}
	}
	return out.String()
}

func extractPDFContentStreamOperators(stream []byte, out *strings.Builder) {
	i := 0
	n := len(stream)
	for i < n {
		switch stream[i] {
		case '(':
			i++
			var lit []byte
			depth := 1
			for i < n && depth > 0 {
				ch := stream[i]
				if ch == '\\' && i+1 < n {
					i++
					switch stream[i] {
					case 'n':
						lit = append(lit, '\n')
					case 'r':
						lit = append(lit, '\r')
					case 't':
						lit = append(lit, '\t')
					default:
						lit = append(lit, stream[i])
					}
				} else if ch == '(' {
					depth++
					lit = append(lit, ch)
				} else if ch == ')' {
					depth--
					if depth > 0 {
						lit = append(lit, ch)
					}
				} else {
					lit = append(lit, ch)
				}
				i++
			}
			txt := decodePDFStringBytes(lit)
			if txt != "" {
				out.WriteString(txt)
			}
		case '<':
			if i+1 < n && stream[i+1] == '<' {
				i += 2
				continue
			}
			end := bytes.IndexByte(stream[i+1:], '>')
			if end > 0 && end <= 4096 {
				hexStr := string(bytes.Map(func(r rune) rune {
					if unicode.IsSpace(r) {
						return -1
					}
					return r
				}, stream[i+1:i+1+end]))
				if len(hexStr)%2 == 1 {
					hexStr += "0"
				}
				if decoded, err := hex.DecodeString(hexStr); err == nil && len(decoded) > 0 {
					if len(decoded) >= 2 && decoded[0] == 0xFE && decoded[1] == 0xFF {
						out.WriteString(decodeUTF16BE(decoded[2:]))
					}
				}
				i += end + 2
				continue
			}
			i++
		case 'E':
			if i+1 < n && stream[i+1] == 'T' {
				out.WriteString("\n")
				i += 2
				continue
			}
			i++
		default:
			i++
		}
	}
}

func decodePDFStringBytes(b []byte) string {
	if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		return decodeUTF16BE(b[2:])
	}
	if utf8.Valid(b) {
		var clean strings.Builder
		for _, r := range string(b) {
			if unicode.IsPrint(r) || unicode.IsSpace(r) {
				clean.WriteRune(r)
			}
		}
		return clean.String()
	}
	return ""
}

// ==================== Pure-Go Excel (.xlsx) Parser ====================

func parseXlsxContent(raw []byte) (string, int, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", 0, err
	}

	sharedStrings := []string{}
	sheetFiles := []*zip.File{}

	for _, f := range zr.File {
		nameLower := strings.ToLower(f.Name)
		if nameLower == "xl/sharedstrings.xml" {
			rc, oErr := f.Open()
			if oErr == nil {
				tree, _ := parseXMLTree(io.LimitReader(rc, 8*1024*1024))
				rc.Close()
				for _, si := range tree.Children {
					for _, item := range si.Children {
						if item.Local == "si" {
							sharedStrings = append(sharedStrings, collectAllText(item))
						}
					}
				}
			}
		} else if strings.HasPrefix(nameLower, "xl/worksheets/sheet") && strings.HasSuffix(nameLower, ".xml") {
			sheetFiles = append(sheetFiles, f)
		}
	}

	sort.Slice(sheetFiles, func(i, j int) bool { return sheetFiles[i].Name < sheetFiles[j].Name })
	var out strings.Builder

	for idx, sf := range sheetFiles {
		rc, oErr := sf.Open()
		if oErr != nil {
			continue
		}
		tree, _ := parseXMLTree(io.LimitReader(rc, 8*1024*1024))
		rc.Close()

		out.WriteString(fmt.Sprintf("### 工作表 %d (%s)\n", idx+1, filepath.Base(sf.Name)))
		rowCount := 0
		for _, top := range tree.Children {
			sheetData := findChildByLocal(top, "sheetData")
			if sheetData == nil {
				continue
			}
			for _, rowNode := range sheetData.Children {
				if rowNode.Local != "row" || rowCount >= 200 {
					continue
				}
				cells := []string{}
				for _, cNode := range rowNode.Children {
					if cNode.Local != "c" {
						continue
					}
					cType := cNode.Attrs["t"]
					val := ""
					if cType == "inlineStr" {
						val = collectAllText(findChildByLocal(cNode, "is"))
					} else if vNode := findChildByLocal(cNode, "v"); vNode != nil {
						rawVal := strings.TrimSpace(vNode.Text)
						if cType == "s" {
							if sIdx, convErr := strconv.Atoi(rawVal); convErr == nil && sIdx >= 0 && sIdx < len(sharedStrings) {
								val = sharedStrings[sIdx]
							}
						} else {
							val = rawVal
						}
					}
					cells = append(cells, strings.Join(strings.Fields(val), " "))
				}
				if len(cells) > 0 {
					out.WriteString("| " + strings.Join(cells, " | ") + " |\n")
					rowCount++
				}
			}
		}
		out.WriteString("\n")
	}

	return strings.TrimSpace(out.String()), len(sheetFiles), nil
}

func collectAllText(n *xmlTreeNode) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	if n.Local == "t" {
		b.WriteString(n.Text)
	}
	for _, c := range n.Children {
		b.WriteString(collectAllText(c))
	}
	return b.String()
}

// ==================== Smart Text Encoding Decoder ====================

func decodeSmartText(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	// Strip UTF-8 BOM
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		return string(raw[3:])
	}
	// UTF-16BE BOM
	if bytes.HasPrefix(raw, []byte{0xFE, 0xFF}) {
		return decodeUTF16BE(raw[2:])
	}
	// UTF-16LE BOM
	if bytes.HasPrefix(raw, []byte{0xFF, 0xFE}) {
		return decodeUTF16LE(raw[2:])
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	// Lossy rune cleanup for legacy encodings
	return strings.ToValidUTF8(string(raw), "")
}

func decodeUTF16BE(b []byte) string {
	u16 := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u16 = append(u16, binary.BigEndian.Uint16(b[i:i+2]))
	}
	return string(utf16.Decode(u16))
}

func decodeUTF16LE(b []byte) string {
	u16 := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u16 = append(u16, binary.LittleEndian.Uint16(b[i:i+2]))
	}
	return string(utf16.Decode(u16))
}
