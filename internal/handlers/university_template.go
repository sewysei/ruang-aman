package handlers

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
)

func (h *UniversityHandler) GetApplicationTemplate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeUniversityResponse(w, http.StatusMethodNotAllowed, map[string]interface{}{
			"success": false, "message": "Metode permintaan belum didukung.",
		})
		return
	}
	document, err := buildUniversityApplicationTemplate()
	if err != nil {
		writeUniversityResponse(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false, "message": "Template pengajuan belum dapat disiapkan. Silakan coba kembali.",
		})
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Disposition", `attachment; filename="template-pengajuan-universitas.docx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(document)
}

func buildUniversityApplicationTemplate() ([]byte, error) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/document.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:r><w:rPr><w:b/></w:rPr><w:t>TEMPLATE PENGAJUAN PENAMBAHAN UNIVERSITAS</w:t></w:r></w:p>
<w:p><w:r><w:t>Kepada Yth. Super Admin Ruang Aman</w:t></w:r></w:p>
<w:p><w:r><w:t>Dengan hormat, kami mengajukan penambahan universitas dan pembentukan layanan Satgas pada platform Ruang Aman.</w:t></w:r></w:p>
<w:p><w:r><w:t>Nama Universitas: __________________________________________</w:t></w:r></w:p>
<w:p><w:r><w:t>Kota: __________________________ Provinsi: __________________________</w:t></w:r></w:p>
<w:p><w:r><w:t>Nama Penanggung Jawab: __________________________________________</w:t></w:r></w:p>
<w:p><w:r><w:t>Jabatan: __________________________________________</w:t></w:r></w:p>
<w:p><w:r><w:t>Alasan Pengajuan: ________________________________________________</w:t></w:r></w:p>
<w:p><w:r><w:t>__________________________________________________________________</w:t></w:r></w:p>
<w:p><w:r><w:t>Dengan ini kami menyatakan bahwa informasi yang disampaikan benar dan menyetujui peninjauan pengajuan oleh Ruang Aman.</w:t></w:r></w:p>
<w:p><w:r><w:t>Tempat, tanggal: __________________________</w:t></w:r></w:p>
<w:p><w:r><w:t>Tanda tangan dan stempel resmi universitas:</w:t></w:r></w:p>
<w:p><w:r><w:t></w:t></w:r></w:p><w:p><w:r><w:t></w:t></w:r></w:p><w:p><w:r><w:t></w:t></w:r></w:p>
<w:p><w:r><w:t>Nama terang: __________________________________________</w:t></w:r></w:p>
<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr>
</w:body></w:document>`,
	}
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			_ = writer.Close()
			return nil, fmt.Errorf("create DOCX entry: %w", err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			_ = writer.Close()
			return nil, fmt.Errorf("write DOCX entry: %w", err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("finalize DOCX template: %w", err)
	}
	return buffer.Bytes(), nil
}
