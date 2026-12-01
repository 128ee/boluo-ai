package provider

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSub2APICallWithConfigUsesChannelCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected request path %q", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer channel-key" {
			t.Errorf("unexpected authorization header %q", got)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()

	if _, err := sub2APICallWithConfig(http.MethodGet, "/v1/models", nil, server.URL, "channel-key"); err != nil {
		t.Fatalf("channel request failed: %v", err)
	}
}

func TestSub2APICallWithConfigRejectsMissingBaseURL(t *testing.T) {
	_, err := sub2APICallWithConfig(http.MethodGet, "/v1/models", nil, "", "key")
	if err == nil || err.Error() != "Sub2API Base URL 未配置" {
		t.Fatalf("expected clear missing Base URL error, got %v", err)
	}
}

func TestInferSub2APIVideoModelsFromMetadata(t *testing.T) {
	modalities := inferSub2APIModalities("example-model", `{"video_upstream":"sora","seconds":{"default":5}}`)
	if !contains(modalities, "video") {
		t.Fatalf("expected video modality, got %v", modalities)
	}
}
