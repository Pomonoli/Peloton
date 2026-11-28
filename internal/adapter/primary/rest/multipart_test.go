package rest

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadMultipartUploadEnforcesFileLimit(t *testing.T) {
	const maxSize = uploadFormOverhead + 16
	for _, tc := range []struct {
		name string
		size int
		want int
	}{
		{"at limit", maxSize, http.StatusOK},
		{"over file limit", maxSize + 1, http.StatusRequestEntityTooLarge},
		{"over body limit", maxSize + uploadFormOverhead, http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			err := form.WriteField("caption", "Test caption")
			if err != nil {
				t.Fatal(err)
			}
			file, err := form.CreateFormFile("file", "ride.gpx")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write(bytes.Repeat([]byte("x"), tc.size)); err != nil {
				t.Fatal(err)
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/", &body)
			req.Header.Set("Content-Type", form.FormDataContentType())
			w := httptest.NewRecorder()
			raw, name, ok := readMultipartUpload(w, req, maxSize)
			if w.Code != tc.want || ok != (tc.want == http.StatusOK) {
				t.Fatalf("upload status = %d, ok = %v, want status %d", w.Code, ok, tc.want)
			}
			if ok && (len(raw) != tc.size || name != "ride.gpx" || req.FormValue("caption") != "Test caption") {
				t.Fatalf("valid upload lost file or form data")
			}
		})
	}
}

func TestDecodeJSONBodyRequiresOneValueWithinLimit(t *testing.T) {
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{"{}\n", true},
		{"{} {}", false},
		{"{} " + strings.Repeat(" ", 1<<20), false},
	} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		err := decodeJSONBody(req, &struct{}{})
		if (err == nil) != tc.ok {
			t.Errorf("body length %d: decode error = %v, want success = %v", len(tc.body), err, tc.ok)
		}
	}
}
