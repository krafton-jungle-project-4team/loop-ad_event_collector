package event

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParsePrivacyPayloadAcceptsCanonicalEvent(t *testing.T) {
	payload, normalized, err := ParsePrivacyPayload([]byte(validPrivacyPayload))
	if err != nil {
		t.Fatalf("ParsePrivacyPayload() error = %v", err)
	}
	if payload.ProjectID != "demo_project" {
		t.Fatalf("ProjectID = %q", payload.ProjectID)
	}

	var decoded map[string]any
	if err := json.Unmarshal(normalized, &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if _, exists := decoded["user_id"]; exists {
		t.Fatal("normalized payload must not contain user_id")
	}
}

func TestParsePrivacyPayloadRejectsNestedPersonalData(t *testing.T) {
	body := strings.Replace(validPrivacyPayload, `"destination_id":"jeju"`, `"profile":{"email":"guest@example.com"}`, 1)
	_, _, err := ParsePrivacyPayload([]byte(body))
	if err == nil || !strings.Contains(err.Error(), "forbidden privacy field properties.profile.email") {
		t.Fatalf("error = %v", err)
	}
}

func TestParsePrivacyPayloadRejectsRawUserID(t *testing.T) {
	body := strings.Replace(validPrivacyPayload, `"properties":{`, `"properties":{"user_id":"customer-1",`, 1)
	_, _, err := ParsePrivacyPayload([]byte(body))
	if err == nil || !strings.Contains(err.Error(), "forbidden privacy field") {
		t.Fatalf("error = %v", err)
	}
}

const validPrivacyPayload = `{
	"envelope_version":"privacy-event.v2",
	"project_id":"demo_project",
	"schema_version":"hotel_rec_promo.v1",
	"event_id":"evt_private_001",
	"event_name":"hotel_search",
	"event_time":"2026-07-23T10:00:00Z",
	"source":"private_connector",
	"subject_id":"sub_15d6d4bda1882ae636a857db0c4932223a8d321d8020374cf9edcbb71f5e2963",
	"identity_namespace":"hotel-customer",
	"identity_key_version":"key-v1",
	"session_id":null,
	"consent":{
		"status":"granted",
		"policy_version":"privacy-policy.v1",
		"purpose_ids":["personalized_marketing"]
	},
	"properties":{"destination_id":"jeju"}
}`
