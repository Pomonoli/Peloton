package rest

import (
	"errors"
	"io"
	"net/http"
)

const uploadFormOverhead = 1 << 20

// readMultipartUpload reads the file field without silently truncating it.
// Non-file fields remain available to the handler after temporary files are removed.
func readMultipartUpload(w http.ResponseWriter, r *http.Request, maxFileSize int64) ([]byte, string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFileSize+uploadFormOverhead)
	err := r.ParseMultipartForm(uploadFormOverhead) //nolint:gosec // G120: body capped above
	if r.MultipartForm != nil {
		defer func() { _ = r.MultipartForm.RemoveAll() }()
	}
	if err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			http.Error(w, "upload exceeds the size limit", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "bad multipart form", http.StatusBadRequest)
		}
		return nil, "", false
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file field", http.StatusBadRequest)
		return nil, "", false
	}
	defer func() { _ = file.Close() }()
	if header.Size > maxFileSize {
		http.Error(w, "file exceeds the upload limit", http.StatusRequestEntityTooLarge)
		return nil, "", false
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxFileSize))
	if err != nil {
		http.Error(w, "read file failed", http.StatusBadRequest)
		return nil, "", false
	}
	return raw, header.Filename, true
}
