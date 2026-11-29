package app

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPublicMultipartEndpointsRejectOversizedBodies(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	instance, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		path  string
		field string
	}{
		{name: "report", path: "/api/reports/create", field: "evidence_files"},
		{name: "vault", path: "/api/vault/upload", field: "evidence_file"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			part, err := form.CreateFormFile(tc.field, "example.pdf")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write(bytes.Repeat([]byte("x"), 10<<20)); err != nil {
				t.Fatal(err)
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, tc.path, &body)
			req.Header.Set("Content-Type", form.FormDataContentType())
			res := httptest.NewRecorder()
			instance.Handler.ServeHTTP(res, req)
			if res.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("expected 413, got %d: %s", res.Code, res.Body.String())
			}
		})
	}
}
