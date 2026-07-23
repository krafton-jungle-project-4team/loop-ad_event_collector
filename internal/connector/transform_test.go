package connector

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTransformIsDeterministicAndRemovesRawIdentity(t *testing.T) {
	source := SourceEvent{
		ExternalUserID: "customer-42",
		SchemaVersion:  "hotel_rec_promo.v1",
		EventID:        "evt-1",
		EventName:      "hotel_search",
		EventTime:      "2026-07-23T10:00:00Z",
		ConsentStatus:  "granted",
		Properties:     map[string]any{"destination_id": "jeju"},
	}
	cfg := TransformConfig{
		ProjectID:          "demo_project",
		IdentityNamespace:  "hotel-customer",
		IdentityKeyVersion: "key-v1",
		PolicyVersion:      "privacy-policy.v1",
		PurposeIDs:         []string{"personalized_marketing"},
		HMACKey:            []byte("0123456789abcdef0123456789abcdef"),
	}

	first, err := Transform(source, cfg)
	if err != nil {
		t.Fatalf("Transform() error = %v", err)
	}
	second, err := Transform(source, cfg)
	if err != nil {
		t.Fatalf("Transform() second error = %v", err)
	}
	if first.SubjectID != second.SubjectID {
		t.Fatalf("subject ids differ: %q != %q", first.SubjectID, second.SubjectID)
	}

	body, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), source.ExternalUserID) || strings.Contains(string(body), "external_user_id") {
		t.Fatalf("transformed body leaks source identity: %s", body)
	}
}

func TestTransformSeparatesNamespaces(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	first := PseudonymousSubjectID(key, "hotel-customer", "customer-42")
	second := PseudonymousSubjectID(key, "retail-customer", "customer-42")
	if first == second {
		t.Fatal("different namespaces must produce different subject ids")
	}
}
