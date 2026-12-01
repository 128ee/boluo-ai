package storage

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUploadBase64ImageUsesLocalStorageWhenOSSIsUnavailable(t *testing.T) {
	previousRoot := localStorageRoot
	previousEnabled := localStorageEnabled
	previousBucket := bucket
	localStorageRoot = t.TempDir()
	localStorageEnabled = true
	bucket = nil
	t.Cleanup(func() {
		localStorageRoot = previousRoot
		localStorageEnabled = previousEnabled
		bucket = previousBucket
	})

	data := []byte("test-image")
	url, err := UploadBase64Image(base64.StdEncoding.EncodeToString(data), "user-1", "banana")
	if err != nil {
		t.Fatalf("UploadBase64Image returned error: %v", err)
	}
	if !strings.HasPrefix(url, "/uploads/banana/") {
		t.Fatalf("unexpected local URL: %s", url)
	}

	path := filepath.Join(localStorageRoot, filepath.FromSlash(strings.TrimPrefix(url, "/uploads/")))
	stored, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read uploaded image: %v", err)
	}
	if string(stored) != string(data) {
		t.Fatalf("stored image differs from uploaded bytes")
	}
}
