package mail

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const defaultSequenzyAPIURL = "https://api.sequenzy.com/api/v1/transactional/send"

type sequenzyRequest struct {
	To      string `json:"to"`
	From    string `json:"from"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

type sequenzyResponse struct {
	Success     *bool  `json:"success"`
	EmailSendID string `json:"emailSendId"`
	Error       string `json:"error"`
}

func shouldUseSequenzy(smtpHost string) bool {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("EMAIL_PROVIDER")))
	if provider == "sequenzy" {
		return true
	}
	if provider == "smtp" {
		return false
	}
	return strings.TrimSpace(os.Getenv("SEQUENZY_API_KEY")) != "" && strings.TrimSpace(smtpHost) == ""
}

func sendViaSequenzy(apiKey, apiURL, from, to, subject, htmlBody string, client *http.Client) (string, error) {
	if strings.TrimSpace(apiKey) == "" {
		return "", fmt.Errorf("sequenzy api key is required")
	}
	endpoint := strings.TrimSpace(apiURL)
	if endpoint == "" {
		endpoint = defaultSequenzyAPIURL
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	payload, err := json.Marshal(sequenzyRequest{
		To:      to,
		From:    from,
		Subject: subject,
		Body:    htmlBody,
	})
	if err != nil {
		return "", fmt.Errorf("marshal sequenzy payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("build sequenzy request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("send sequenzy request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read sequenzy response: %w", err)
	}

	var parsed sequenzyResponse
	unmarshalErr := json.Unmarshal(raw, &parsed)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := parsed.Error
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return "", fmt.Errorf("sequenzy api error (%d): %s", resp.StatusCode, msg)
	}

	if unmarshalErr != nil {
		return "", fmt.Errorf("decode sequenzy response: %w", unmarshalErr)
	}
	if parsed.Success == nil || !*parsed.Success {
		msg := parsed.Error
		if msg == "" {
			msg = "unexpected response payload"
		}
		return "", fmt.Errorf("sequenzy api error (%d): %s", resp.StatusCode, msg)
	}

	return parsed.EmailSendID, nil
}
