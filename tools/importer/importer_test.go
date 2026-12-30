package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestOMathToLaTeXConversion(t *testing.T) {
	sampleXML := `<w:p xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	                   xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math">
		<w:r><w:t>解方程：</w:t></w:r>
		<m:oMath>
			<m:f>
				<m:num><m:sSup><m:e><m:r><m:t>x</m:t></m:r></m:e><m:sup><m:r><m:t>2</m:t></m:r></m:sup></m:sSup><m:r><m:t>-4</m:t></m:r></m:num>
				<m:den><m:r><m:t>x-2</m:t></m:r></m:den>
			</m:f>
			<m:r><m:t>=</m:t></m:r>
			<m:rad><m:deg/><m:e><m:r><m:t>3</m:t></m:r></m:e></m:rad>
		</m:oMath>
	</w:p>`

	node, err := parseXMLTree(strings.NewReader(sampleXML))
	if err != nil {
		t.Fatalf("parseXMLTree failed: %v", err)
	}
	got, _ := renderParagraph(node, nil, nil)
	want := `解方程：$\frac{x^{2}-4}{x-2}=\sqrt{3}$`
	if got != want {
		t.Fatalf("renderParagraph oMath mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestGeneratedSeedJSONReferentialIntegrity(t *testing.T) {
	srcDir := `C:\Users\16790\Downloads\Downloads`
	seedDir := filepath.Clean(`..\..\backend\data\seed`)
	mediaDir := filepath.Clean(`..\..\backend\uploads\exam_media`)

	if err := validateExistingJSON(srcDir, seedDir, mediaDir); err != nil {
		t.Fatalf("seed JSON validation failed: %v", err)
	}
}
