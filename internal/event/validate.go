package event

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/go-playground/validator/v10"
)

var validate = newValidator()

// SDKPayload는 hotel_rec_promo.v1 공통 envelope의 top-level JSON 형식입니다.
type SDKPayload struct {
	ProjectID      string  `json:"project_id" validate:"required"`
	WriteKey       string  `json:"write_key" validate:"required"`
	SchemaVersion  string  `json:"schema_version" validate:"required,eq=hotel_rec_promo.v1"`
	EventID        string  `json:"event_id" validate:"required"`
	EventName      string  `json:"event_name" validate:"required"`
	EventTime      string  `json:"event_time" validate:"required,rfc3339nano"`
	Source         string  `json:"source" validate:"required,oneof=browser_sdk redirect"`
	UserID         string  `json:"user_id" validate:"required"`
	SessionID      *string `json:"session_id"`
	PropertiesJSON string  `json:"properties_json" validate:"required,jsonobject"`
}

// ValidateSDKPayload는 Kafka에 보낼 원문 본문을 변경하지 않고 공통 envelope만 검증합니다.
func ValidateSDKPayload(body []byte) error {
	var payload SDKPayload
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		return fmt.Errorf("event body must match SDK JSON payload: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("event body must contain one JSON object")
	}
	if err := validate.Struct(payload); err != nil {
		return fmt.Errorf("event payload is invalid: %w", err)
	}
	if err := validateSessionID(payload); err != nil {
		return fmt.Errorf("event payload is invalid: %w", err)
	}
	return nil
}

func validateSessionID(payload SDKPayload) error {
	if payload.Source != "browser_sdk" {
		return nil
	}
	if payload.SessionID == nil || *payload.SessionID == "" {
		return errors.New("session_id is required for browser_sdk events")
	}
	return nil
}

// newValidator는 SDK 이벤트 계약에 필요한 커스텀 검증 규칙을 등록합니다.
func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	_ = v.RegisterValidation("rfc3339nano", validateRFC3339Nano)
	_ = v.RegisterValidation("jsonobject", validateJSONObjectString)
	return v
}

// validateRFC3339Nano는 SDK가 생성한 event_time 문자열을 Go 표준 시간 파서로 검증합니다.
func validateRFC3339Nano(field validator.FieldLevel) bool {
	_, err := time.Parse(time.RFC3339Nano, field.Field().String())
	return err == nil
}

// validateJSONObjectString은 properties_json이 JSON 객체 문자열인지 검증합니다.
func validateJSONObjectString(field validator.FieldLevel) bool {
	raw := []byte(field.Field().String())
	trimmed := bytes.TrimSpace(raw)
	if !bytes.HasPrefix(trimmed, []byte("{")) || !bytes.HasSuffix(trimmed, []byte("}")) {
		return false
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	var value map[string]json.RawMessage
	if err := decoder.Decode(&value); err != nil {
		return false
	}
	return errors.Is(decoder.Decode(&struct{}{}), io.EOF)
}
