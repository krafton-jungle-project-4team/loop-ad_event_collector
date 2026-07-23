package event

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const PrivacyEnvelopeVersion = "privacy-event.v2"

var (
	subjectIDPattern  = regexp.MustCompile(`^sub_[0-9a-f]{64}$`)
	contractIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	forbiddenKeys     = map[string]struct{}{
		"userid":                     {},
		"externaluserid":             {},
		"customerid":                 {},
		"email":                      {},
		"emailaddress":               {},
		"phone":                      {},
		"phonenumber":                {},
		"mobile":                     {},
		"mobilenumber":               {},
		"name":                       {},
		"fullname":                   {},
		"firstname":                  {},
		"lastname":                   {},
		"customername":               {},
		"address":                    {},
		"postaladdress":              {},
		"birthdate":                  {},
		"dateofbirth":                {},
		"password":                   {},
		"cardnumber":                 {},
		"accountnumber":              {},
		"residentregistrationnumber": {},
	}
)

// PrivacyConsent는 고객사 Connector가 수집 시점에 확인한 동의 증적입니다.
type PrivacyConsent struct {
	Status        string   `json:"status"`
	PolicyVersion string   `json:"policy_version"`
	PurposeIDs    []string `json:"purpose_ids"`
}

// PrivacyPayload는 원본 고객 식별자를 포함하지 않는 privacy-event.v2 계약입니다.
type PrivacyPayload struct {
	EnvelopeVersion    string         `json:"envelope_version"`
	ProjectID          string         `json:"project_id"`
	SchemaVersion      string         `json:"schema_version"`
	EventID            string         `json:"event_id"`
	EventName          string         `json:"event_name"`
	EventTime          string         `json:"event_time"`
	Source             string         `json:"source"`
	SubjectID          string         `json:"subject_id"`
	IdentityNamespace  string         `json:"identity_namespace"`
	IdentityKeyVersion string         `json:"identity_key_version"`
	SessionID          *string        `json:"session_id,omitempty"`
	Consent            PrivacyConsent `json:"consent"`
	Properties         map[string]any `json:"properties"`
}

// ParsePrivacyPayload는 v2 본문을 strict decode하고 Kafka에 보낼 정규 JSON을 반환합니다.
func ParsePrivacyPayload(body []byte) (PrivacyPayload, []byte, error) {
	var payload PrivacyPayload
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return PrivacyPayload{}, nil, fmt.Errorf("event body must match privacy JSON payload: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return PrivacyPayload{}, nil, fmt.Errorf("event body must contain one JSON object")
	}
	if err := ValidatePrivacyPayload(payload); err != nil {
		return PrivacyPayload{}, nil, err
	}

	normalized, err := json.Marshal(payload)
	if err != nil {
		return PrivacyPayload{}, nil, fmt.Errorf("normalize privacy event: %w", err)
	}
	return payload, normalized, nil
}

// ValidatePrivacyPayload는 식별자, 동의와 개인정보 denylist를 함께 검증합니다.
func ValidatePrivacyPayload(payload PrivacyPayload) error {
	switch {
	case payload.EnvelopeVersion != PrivacyEnvelopeVersion:
		return fmt.Errorf("event payload is invalid: envelope_version must be %s", PrivacyEnvelopeVersion)
	case strings.TrimSpace(payload.ProjectID) == "":
		return fmt.Errorf("event payload is invalid: project_id is required")
	case strings.TrimSpace(payload.SchemaVersion) == "":
		return fmt.Errorf("event payload is invalid: schema_version is required")
	case strings.TrimSpace(payload.EventID) == "":
		return fmt.Errorf("event payload is invalid: event_id is required")
	case strings.TrimSpace(payload.EventName) == "":
		return fmt.Errorf("event payload is invalid: event_name is required")
	case !subjectIDPattern.MatchString(payload.SubjectID):
		return fmt.Errorf("event payload is invalid: subject_id must be a sub_ prefixed SHA-256 digest")
	case !contractIDPattern.MatchString(payload.IdentityNamespace):
		return fmt.Errorf("event payload is invalid: identity_namespace is invalid")
	case !contractIDPattern.MatchString(payload.IdentityKeyVersion):
		return fmt.Errorf("event payload is invalid: identity_key_version is invalid")
	case payload.Source != "private_connector" && payload.Source != "browser_sdk":
		return fmt.Errorf("event payload is invalid: source is unsupported")
	}

	if _, err := time.Parse(time.RFC3339Nano, payload.EventTime); err != nil {
		return fmt.Errorf("event payload is invalid: event_time must be RFC3339: %w", err)
	}
	if payload.Source == "browser_sdk" && (payload.SessionID == nil || strings.TrimSpace(*payload.SessionID) == "") {
		return fmt.Errorf("event payload is invalid: session_id is required for browser_sdk events")
	}
	if err := validatePrivacyConsent(payload.Consent); err != nil {
		return err
	}
	if payload.Properties == nil {
		return fmt.Errorf("event payload is invalid: properties must be an object")
	}
	if path, found := findForbiddenPrivacyKey(payload.Properties, "properties"); found {
		return fmt.Errorf("event payload is invalid: forbidden privacy field %s", path)
	}
	return nil
}

func validatePrivacyConsent(consent PrivacyConsent) error {
	if consent.Status != "granted" {
		return fmt.Errorf("event payload is invalid: consent status must be granted")
	}
	if !contractIDPattern.MatchString(consent.PolicyVersion) {
		return fmt.Errorf("event payload is invalid: consent policy_version is invalid")
	}
	if len(consent.PurposeIDs) == 0 {
		return fmt.Errorf("event payload is invalid: consent purpose_ids is required")
	}
	seen := make(map[string]struct{}, len(consent.PurposeIDs))
	for _, purposeID := range consent.PurposeIDs {
		if !contractIDPattern.MatchString(purposeID) {
			return fmt.Errorf("event payload is invalid: consent purpose_id is invalid")
		}
		if _, exists := seen[purposeID]; exists {
			return fmt.Errorf("event payload is invalid: consent purpose_ids must be unique")
		}
		seen[purposeID] = struct{}{}
	}
	return nil
}

func findForbiddenPrivacyKey(value any, path string) (string, bool) {
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			childPath := path + "." + key
			_, forbidden := forbiddenKeys[normalizePrivacyKey(key)]
			if childPath != "properties.sdk.name" && forbidden {
				return childPath, true
			}
			if foundPath, found := findForbiddenPrivacyKey(child, childPath); found {
				return foundPath, true
			}
		}
	case []any:
		for index, child := range typed {
			if foundPath, found := findForbiddenPrivacyKey(child, fmt.Sprintf("%s[%d]", path, index)); found {
				return foundPath, true
			}
		}
	}
	return "", false
}

func normalizePrivacyKey(value string) string {
	var builder strings.Builder
	for _, char := range strings.ToLower(value) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}
