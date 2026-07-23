package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/krafton-jungle-project-4team/loop-ad_event_collector/internal/connector"
)

type options struct {
	inputPath         string
	outputPath        string
	projectID         string
	namespace         string
	keyVersion        string
	policyVersion     string
	purposeIDs        string
	hmacKeyEnv        string
	endpoint          string
	connectorTokenEnv string
}

func main() {
	cfg := parseFlags()
	if err := run(context.Background(), cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func parseFlags() options {
	var cfg options
	flag.StringVar(&cfg.inputPath, "input-path", "", "customer-side JSONL input path")
	flag.StringVar(&cfg.outputPath, "output-path", "", "pseudonymous JSONL output path")
	flag.StringVar(&cfg.projectID, "project-id", "", "LoopAd project id")
	flag.StringVar(&cfg.namespace, "identity-namespace", "", "customer identity namespace")
	flag.StringVar(&cfg.keyVersion, "identity-key-version", "", "customer HMAC key version")
	flag.StringVar(&cfg.policyVersion, "policy-version", "", "consent policy version")
	flag.StringVar(&cfg.purposeIDs, "purpose-ids", "", "comma-separated consent purpose ids")
	flag.StringVar(&cfg.hmacKeyEnv, "hmac-key-env", "", "environment variable holding the customer HMAC key")
	flag.StringVar(&cfg.endpoint, "endpoint", "", "optional LoopAd private collector endpoint")
	flag.StringVar(&cfg.connectorTokenEnv, "connector-token-env", "", "environment variable holding the connector bearer token")
	flag.Parse()
	return cfg
}

func run(ctx context.Context, cfg options) error {
	if err := validateOptions(cfg); err != nil {
		return err
	}
	hmacKey, ok := os.LookupEnv(cfg.hmacKeyEnv)
	if !ok || hmacKey == "" {
		return fmt.Errorf("HMAC key environment variable %s is not set", cfg.hmacKeyEnv)
	}
	var connectorToken string
	if cfg.endpoint != "" {
		var exists bool
		connectorToken, exists = os.LookupEnv(cfg.connectorTokenEnv)
		if !exists || connectorToken == "" {
			return fmt.Errorf("connector token environment variable %s is not set", cfg.connectorTokenEnv)
		}
	}

	input, err := os.Open(cfg.inputPath)
	if err != nil {
		return fmt.Errorf("open input: %w", err)
	}
	defer input.Close()
	output, err := os.OpenFile(cfg.outputPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open output: %w", err)
	}
	defer output.Close()

	transformConfig := connector.TransformConfig{
		ProjectID:          cfg.projectID,
		IdentityNamespace:  cfg.namespace,
		IdentityKeyVersion: cfg.keyVersion,
		PolicyVersion:      cfg.policyVersion,
		PurposeIDs:         splitPurposeIDs(cfg.purposeIDs),
		HMACKey:            []byte(hmacKey),
	}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	writer := bufio.NewWriter(output)
	defer writer.Flush()

	count := 0
	for scanner.Scan() {
		count++
		var source connector.SourceEvent
		decoder := json.NewDecoder(bytes.NewReader(scanner.Bytes()))
		decoder.DisallowUnknownFields()
		decoder.UseNumber()
		if err := decoder.Decode(&source); err != nil {
			return fmt.Errorf("decode input line %d: %w", count, err)
		}
		if err := ensureEOF(decoder); err != nil {
			return fmt.Errorf("decode input line %d: %w", count, err)
		}

		payload, err := connector.Transform(source, transformConfig)
		if err != nil {
			return fmt.Errorf("transform input line %d: %w", count, err)
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("encode output line %d: %w", count, err)
		}
		if _, err := writer.Write(append(body, '\n')); err != nil {
			return fmt.Errorf("write output line %d: %w", count, err)
		}
		if cfg.endpoint != "" {
			if err := send(ctx, cfg.endpoint, connectorToken, body); err != nil {
				return fmt.Errorf("send output line %d: %w", count, err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scan input: %w", err)
	}
	if count == 0 {
		return fmt.Errorf("input contains no events")
	}
	fmt.Printf("private connector transformed %d event(s)\n", count)
	return nil
}

func validateOptions(cfg options) error {
	required := map[string]string{
		"input-path":           cfg.inputPath,
		"output-path":          cfg.outputPath,
		"project-id":           cfg.projectID,
		"identity-namespace":   cfg.namespace,
		"identity-key-version": cfg.keyVersion,
		"policy-version":       cfg.policyVersion,
		"purpose-ids":          cfg.purposeIDs,
		"hmac-key-env":         cfg.hmacKeyEnv,
	}
	for name, value := range required {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("--%s is required", name)
		}
	}
	if cfg.endpoint != "" && strings.TrimSpace(cfg.connectorTokenEnv) == "" {
		return fmt.Errorf("--connector-token-env is required with --endpoint")
	}
	return nil
}

func splitPurposeIDs(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func ensureEOF(decoder *json.Decoder) error {
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("expected one JSON object")
	}
	return nil
}

func send(ctx context.Context, endpoint string, token string, body []byte) error {
	requestContext, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestContext, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("collector returned HTTP %d", response.StatusCode)
	}
	return nil
}
