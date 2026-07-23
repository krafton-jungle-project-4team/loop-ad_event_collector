package connector

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/krafton-jungle-project-4team/loop-ad_event_collector/internal/event"
)

// SourceEvent는 고객사 어댑터가 읽어 온 최소 공통 레코드입니다.
type SourceEvent struct {
	ExternalUserID string         `json:"external_user_id"`
	SchemaVersion  string         `json:"schema_version"`
	EventID        string         `json:"event_id"`
	EventName      string         `json:"event_name"`
	EventTime      string         `json:"event_time"`
	SessionID      *string        `json:"session_id,omitempty"`
	ConsentStatus  string         `json:"consent_status"`
	Properties     map[string]any `json:"properties"`
}

// TransformConfig는 고객사가 명시적으로 소유하는 가명처리와 동의 계약입니다.
type TransformConfig struct {
	ProjectID          string
	IdentityNamespace  string
	IdentityKeyVersion string
	PolicyVersion      string
	PurposeIDs         []string
	HMACKey            []byte
}

// Transform은 원본 식별자를 고객사 환경에서 HMAC subject로 바꿉니다.
func Transform(source SourceEvent, cfg TransformConfig) (event.PrivacyPayload, error) {
	if strings.TrimSpace(source.ExternalUserID) == "" {
		return event.PrivacyPayload{}, fmt.Errorf("external_user_id is required in the customer-side source")
	}
	if source.ConsentStatus != "granted" {
		return event.PrivacyPayload{}, fmt.Errorf("source event consent must be granted")
	}
	if len(cfg.HMACKey) < 32 {
		return event.PrivacyPayload{}, fmt.Errorf("HMAC key must contain at least 32 bytes")
	}

	payload := event.PrivacyPayload{
		EnvelopeVersion:    event.PrivacyEnvelopeVersion,
		ProjectID:          cfg.ProjectID,
		SchemaVersion:      source.SchemaVersion,
		EventID:            source.EventID,
		EventName:          source.EventName,
		EventTime:          source.EventTime,
		Source:             "private_connector",
		SubjectID:          PseudonymousSubjectID(cfg.HMACKey, cfg.IdentityNamespace, source.ExternalUserID),
		IdentityNamespace:  cfg.IdentityNamespace,
		IdentityKeyVersion: cfg.IdentityKeyVersion,
		SessionID:          source.SessionID,
		Consent: event.PrivacyConsent{
			Status:        source.ConsentStatus,
			PolicyVersion: cfg.PolicyVersion,
			PurposeIDs:    append([]string(nil), cfg.PurposeIDs...),
		},
		Properties: cloneMap(source.Properties),
	}
	if err := event.ValidatePrivacyPayload(payload); err != nil {
		return event.PrivacyPayload{}, err
	}
	return payload, nil
}

// PseudonymousSubjectID는 namespace를 포함한 결정적 HMAC-SHA256 식별자를 만듭니다.
func PseudonymousSubjectID(key []byte, namespace string, externalUserID string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(namespace))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(externalUserID))
	return "sub_" + hex.EncodeToString(mac.Sum(nil))
}

func cloneMap(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}
