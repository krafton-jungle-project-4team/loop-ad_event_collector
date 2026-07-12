package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/krafton-jungle-project-4team/loop-ad_event_collector/internal/producer"
)

func TestHealthReturnsOK(t *testing.T) {
	app := newTestServer(&fakeProducer{})
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)

	app.Routes().ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if resp.Body.String() != "ok\n" {
		t.Fatalf("body = %q", resp.Body.String())
	}
}

func TestPprofRoutesAreAvailable(t *testing.T) {
	app := newTestServer(&fakeProducer{})

	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "index",
			path: "/debug/pprof/",
			want: "goroutine",
		},
		{
			name: "runtime profile",
			path: "/debug/pprof/goroutine?debug=1",
			want: "goroutine profile",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)

			app.Routes().ServeHTTP(resp, req)

			if resp.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
			}
			if !strings.Contains(resp.Body.String(), tt.want) {
				t.Fatalf("body does not contain %q", tt.want)
			}
		})
	}
}

func TestIngestAcceptsSDKPayloadAtRoot(t *testing.T) {
	producer := &fakeProducer{}
	app := newTestServer(producer)
	body := sdkPayload

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://demo-shoppingmall.dev.loop-ad.org")
	req.Header.Set("X-Request-Id", "req_001")

	app.Routes().ServeHTTP(resp, req)

	if resp.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
	}
	if len(producer.messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(producer.messages))
	}
	if len(producer.messages[0].Key) != 0 {
		t.Fatalf("message key = %q", producer.messages[0].Key)
	}
	if !bytes.Equal(producer.messages[0].Value, []byte(body)) {
		t.Fatalf("message value = %s", producer.messages[0].Value)
	}
	if resp.Header().Get("Access-Control-Allow-Origin") != allowedOrigin {
		t.Fatalf("cors header = %q", resp.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestIngestAcceptsRedirectPayloadAtRoot(t *testing.T) {
	producer := &fakeProducer{}
	app := newTestServer(producer)
	body := redirectPayload

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", allowedOrigin)
	req.Header.Set("X-Request-Id", "req_redirect_001")

	app.Routes().ServeHTTP(resp, req)

	if resp.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
	}
	if len(producer.messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(producer.messages))
	}
	if !bytes.Equal(producer.messages[0].Value, []byte(body)) {
		t.Fatalf("message value = %s", producer.messages[0].Value)
	}
}

func TestIngestAcceptsEventsPath(t *testing.T) {
	app := newTestServer(&fakeProducer{})

	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(sdkPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", allowedOrigin)
	req.Header.Set("X-Request-Id", "req_001")

	app.Routes().ServeHTTP(resp, req)

	if resp.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
	}
}

func TestOptionsReturnsNoContentForIngestPath(t *testing.T) {
	app := newTestServer(&fakeProducer{})
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/events", nil)
	req.Header.Set("Origin", "https://demo-shoppingmall.dev.loop-ad.org")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)

	app.Routes().ServeHTTP(resp, req)

	if resp.Code < 200 || resp.Code >= 300 {
		t.Fatalf("status = %d, want 2xx", resp.Code)
	}
}

func TestIngestRejectsInvalidSDKPayload(t *testing.T) {
	app := newTestServer(&fakeProducer{})
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"event_id":"evt_001"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", allowedOrigin)

	app.Routes().ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusBadRequest)
	}
}

func TestIngestRejectsUnsupportedContentType(t *testing.T) {
	app := newTestServer(&fakeProducer{})
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Origin", allowedOrigin)

	app.Routes().ServeHTTP(resp, req)

	if resp.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusUnsupportedMediaType)
	}
}

func TestIngestRejectsOversizedBody(t *testing.T) {
	app := newTestServer(&fakeProducer{})
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("x", int(maxBodyBytes)+1)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", allowedOrigin)

	app.Routes().ServeHTTP(resp, req)

	if resp.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestIngestReturnsUnavailableWhenProducerFails(t *testing.T) {
	app := newTestServer(&fakeProducer{err: errors.New("kafka down")})
	resp := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(sdkPayload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", allowedOrigin)
	req.Header.Set("X-Request-Id", "req_001")

	app.Routes().ServeHTTP(resp, req)

	if resp.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusServiceUnavailable)
	}
}

func TestIngestRejectsMissingOrDeniedOrigin(t *testing.T) {
	tests := []struct {
		name   string
		origin string
	}{
		{name: "missing"},
		{name: "denied", origin: "https://attacker.example"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			producer := &fakeProducer{}
			app := newTestServer(producer)
			resp := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/events", strings.NewReader(sdkPayload))
			req.Header.Set("Content-Type", "application/json")
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}

			app.Routes().ServeHTTP(resp, req)

			if resp.Code != http.StatusForbidden {
				t.Fatalf("status = %d, body = %s", resp.Code, resp.Body.String())
			}
			if len(producer.messages) != 0 {
				t.Fatalf("messages = %d, want 0", len(producer.messages))
			}
		})
	}
}

const allowedOrigin = "https://demo-shoppingmall.dev.loop-ad.org"

func newTestServer(producer Producer) *Server {
	return New(Config{
		Producer:       producer,
		AllowedOrigins: []string{allowedOrigin},
	})
}

type fakeProducer struct {
	messages []producer.Message
	err      error
}

func (f *fakeProducer) Produce(_ context.Context, message producer.Message) error {
	if f.err != nil {
		return f.err
	}
	f.messages = append(f.messages, message)
	return nil
}

const sdkPayload = `{
	"project_id":"demo-shoppingmall",
	"write_key":"write_key_demo",
	"schema_version":"hotel_rec_promo.v1",
	"event_id":"evt_001",
	"event_name":"page_view",
	"event_time":"2026-06-27T10:00:00.000Z",
	"source":"browser_sdk",
	"user_id":"u_001",
	"session_id":"s_001",
	"properties_json":"{\"campaign_id\":\"cmp_001\",\"ad_experiment_id\":\"ad_exp_001\",\"hotel_cluster\":\"42\",\"page_path\":\"/hotels/123\",\"page\":{\"path\":\"/hotels/123\"},\"sdk\":{\"name\":\"loop-ad_event_sdk\"}}"
}`

const redirectPayload = `{
	"project_id":"demo-shoppingmall",
	"write_key":"write_key_demo",
	"schema_version":"hotel_rec_promo.v1",
	"event_id":"evt_redirect_001",
	"event_name":"campaign_redirect_click",
	"event_time":"2026-06-27T10:00:00.000Z",
	"source":"redirect",
	"user_id":"u_001",
	"session_id":null,
	"properties_json":"{\"campaign_id\":\"cmp_001\",\"promotion_id\":\"promo_001\",\"promotion_run_id\":\"run_001\",\"ad_experiment_id\":\"ad_exp_001\",\"segment_id\":\"seg_001\",\"redirect_id\":\"redir_001\",\"target_url\":\"https://demo-stay.example.com/summer\"}"
}`
