package privateauth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const CredentialsFileEnv = "LOOPAD_PRIVATE_CONNECTOR_CREDENTIALS_FILE"

// LoadOptionalCredentials는 명시적으로 파일 경로가 제공된 경우에만 프로젝트 토큰을 읽습니다.
func LoadOptionalCredentials() (map[string]string, error) {
	path, configured := os.LookupEnv(CredentialsFileEnv)
	if !configured {
		return nil, nil
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("%s must not be empty when configured", CredentialsFileEnv)
	}

	body, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read private connector credentials: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var document struct {
		ProjectTokens map[string]string `json:"project_tokens"`
	}
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("decode private connector credentials: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decode private connector credentials: expected one JSON object")
	}
	if len(document.ProjectTokens) == 0 {
		return nil, fmt.Errorf("private connector credentials must contain project_tokens")
	}

	tokens := make(map[string]string, len(document.ProjectTokens))
	for projectID, token := range document.ProjectTokens {
		projectID = strings.TrimSpace(projectID)
		token = strings.TrimSpace(token)
		if projectID == "" || token == "" {
			return nil, fmt.Errorf("private connector project id and token must not be empty")
		}
		tokens[projectID] = token
	}
	return tokens, nil
}
