package event

import "testing"

func TestValidateSDKPayloadAcceptsSDKPayload(t *testing.T) {
	if err := ValidateSDKPayload([]byte(validSDKPayload)); err != nil {
		t.Fatalf("ValidateSDKPayload() error = %v", err)
	}
}

func TestValidateSDKPayloadAllowsBusinessKeysInsidePropertiesJSON(t *testing.T) {
	body := `{"project_id":"demo","schema_version":"hotel_rec_promo.v1","event_id":"evt_001","event_name":"hotel_detail_view","event_time":"2026-06-27T10:00:00.000Z","source":"browser_sdk","user_id":"u_001","session_id":"s_001","properties_json":"{\"unknown_business_key\":\"kept\",\"hotel_cluster\":\"seoul-family\"}"}`

	if err := ValidateSDKPayload([]byte(body)); err != nil {
		t.Fatalf("ValidateSDKPayload() error = %v", err)
	}
}

func TestValidateSDKPayloadRejectsMissingRequiredField(t *testing.T) {
	body := `{"project_id":"demo","schema_version":"hotel_rec_promo.v1","event_id":"evt_001","event_time":"2026-06-27T10:00:00.000Z","source":"browser_sdk","user_id":"u_001","session_id":"s_001","properties_json":"{}"}`

	if err := ValidateSDKPayload([]byte(body)); err == nil {
		t.Fatal("ValidateSDKPayload() error = nil, want missing event_name error")
	}
}

func TestValidateSDKPayloadRejectsUnknownTopLevelField(t *testing.T) {
	body := `{"project_id":"demo","schema_version":"hotel_rec_promo.v1","event_id":"evt_001","event_name":"promotion_click","event_time":"2026-06-27T10:00:00.000Z","source":"browser_sdk","user_id":"u_001","session_id":"s_001","campaign_id":"must-be-in-properties-json","properties_json":"{}"}`

	if err := ValidateSDKPayload([]byte(body)); err == nil {
		t.Fatal("ValidateSDKPayload() error = nil, want unknown top-level field error")
	}
}

func TestValidateSDKPayloadRejectsInvalidPropertiesJSON(t *testing.T) {
	body := `{"project_id":"demo","schema_version":"hotel_rec_promo.v1","event_id":"evt_001","event_name":"page_view","event_time":"2026-06-27T10:00:00.000Z","source":"browser_sdk","user_id":"u_001","session_id":"s_001","properties_json":"[]"}`

	if err := ValidateSDKPayload([]byte(body)); err == nil {
		t.Fatal("ValidateSDKPayload() error = nil, want properties_json error")
	}
}

const validSDKPayload = `{
	"project_id":"demo-shoppingmall",
	"schema_version":"hotel_rec_promo.v1",
	"event_id":"evt_001",
	"event_name":"hotel_detail_view",
	"event_time":"2026-06-27T10:00:00.000Z",
	"source":"browser_sdk",
	"user_id":"u_001",
	"session_id":"s_001",
	"properties_json":"{\"campaign_id\":\"camp_001\",\"ad_experiment_id\":\"ad_exp_001\",\"hotel_cluster\":\"seoul-family\",\"page\":{\"path\":\"/hotels/123\"},\"sdk\":{\"name\":\"loop-ad_event_sdk\"}}"
}`
