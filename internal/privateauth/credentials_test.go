package privateauth

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOptionalCredentialsDoesNotRequireEnvironment(t *testing.T) {
	t.Setenv(CredentialsFileEnv, "")
	if err := os.Unsetenv(CredentialsFileEnv); err != nil {
		t.Fatal(err)
	}

	tokens, err := LoadOptionalCredentials()
	if err != nil {
		t.Fatalf("LoadOptionalCredentials() error = %v", err)
	}
	if tokens != nil {
		t.Fatalf("tokens = %#v, want nil", tokens)
	}
}

func TestLoadOptionalCredentialsReadsExplicitFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private-connector.json")
	if err := os.WriteFile(path, []byte(`{"project_tokens":{"demo_project":"test-token"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(CredentialsFileEnv, path)

	tokens, err := LoadOptionalCredentials()
	if err != nil {
		t.Fatalf("LoadOptionalCredentials() error = %v", err)
	}
	if tokens["demo_project"] != "test-token" {
		t.Fatalf("tokens = %#v", tokens)
	}
}
