package cloudflare

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	apiToken string
	httpClient *http.Client
}

type ZoneResponse struct {
	Result []Zone `json:"result"`
	Success bool `json:"success"`
	Errors []Error `json:"errors"`
}

type Zone struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type DNSRecordResponse struct {
	Result []DNSRecord `json:"result"`
	Success bool `json:"success"`
	Errors []Error `json:"errors"`
}

type DNSRecord struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     int    `json:"ttl"`
}

type CreateDNSRecordRequest struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	TTL     int    `json:"ttl"`
}

type CreateDNSRecordResponse struct {
	Result DNSRecord `json:"result"`
	Success bool `json:"success"`
	Errors []Error `json:"errors"`
}

func NewClient(apiToken string) *Client {
	return &Client{
		apiToken: apiToken,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) GetZoneID(domain string) (string, error) {
	parts := strings.Split(domain, ".")
	if len(parts) < 2 {
		return "", fmt.Errorf("invalid domain: %s", domain)
	}

	rootDomain := strings.Join(parts[len(parts)-2:], ".")

	url := fmt.Sprintf("https://api.cloudflare.com/client/v4/zones?name=%s", rootDomain)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.apiToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("request cloudflare api: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	var zoneResp ZoneResponse
	if err := json.Unmarshal(body, &zoneResp); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	if !zoneResp.Success {
		if len(zoneResp.Errors) > 0 {
			return "", fmt.Errorf("cloudflare api error: %s", zoneResp.Errors[0].Message)
		}
		return "", fmt.Errorf("cloudflare api error: unknown")
	}

	if len(zoneResp.Result) == 0 {
		return "", fmt.Errorf("zone not found for domain: %s", rootDomain)
	}

	return zoneResp.Result[0].ID, nil
}

func (c *Client) CreateDNSRecord(zoneID, recordType, name, content string, ttl int) error {
	url := fmt.Sprintf("https://api.cloudflare.com/client/v4/zones/%s/dns_records", zoneID)
	
	reqBody := CreateDNSRecordRequest{
		Type:    recordType,
		Name:    name,
		Content: content,
		TTL:     ttl,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequest("POST", url, strings.NewReader(string(jsonData)))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.apiToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request cloudflare api: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	var dnsResp CreateDNSRecordResponse
	if err := json.Unmarshal(body, &dnsResp); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}

	if !dnsResp.Success {
		if len(dnsResp.Errors) > 0 {
			return fmt.Errorf("cloudflare api error: %s", dnsResp.Errors[0].Message)
		}
		return fmt.Errorf("cloudflare api error: unknown")
	}

	return nil
}

func (c *Client) UpdateDNSRecord(zoneID, recordID, recordType, name, content string, ttl int) error {
	url := fmt.Sprintf("https://api.cloudflare.com/client/v4/zones/%s/dns_records/%s", zoneID, recordID)
	
	reqBody := CreateDNSRecordRequest{
		Type:    recordType,
		Name:    name,
		Content: content,
		TTL:     ttl,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequest("PUT", url, strings.NewReader(string(jsonData)))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.apiToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request cloudflare api: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	var dnsResp CreateDNSRecordResponse
	if err := json.Unmarshal(body, &dnsResp); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}

	if !dnsResp.Success {
		if len(dnsResp.Errors) > 0 {
			return fmt.Errorf("cloudflare api error: %s", dnsResp.Errors[0].Message)
		}
		return fmt.Errorf("cloudflare api error: unknown")
	}

	return nil
}

func (c *Client) GetDNSRecord(zoneID, recordType, name string) (*DNSRecord, error) {
	url := fmt.Sprintf("https://api.cloudflare.com/client/v4/zones/%s/dns_records?type=%s&name=%s", zoneID, recordType, name)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.apiToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request cloudflare api: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	var dnsResp DNSRecordResponse
	if err := json.Unmarshal(body, &dnsResp); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	if !dnsResp.Success {
		if len(dnsResp.Errors) > 0 {
			return nil, fmt.Errorf("cloudflare api error: %s", dnsResp.Errors[0].Message)
		}
		return nil, fmt.Errorf("cloudflare api error: unknown")
	}

	if len(dnsResp.Result) == 0 {
		return nil, nil
	}

	return &dnsResp.Result[0], nil
}

func (c *Client) UpsertDNSRecord(zoneID, recordType, name, content string, ttl int) error {
	existing, err := c.GetDNSRecord(zoneID, recordType, name)
	if err != nil {
		return err
	}

	if existing == nil {
		return c.CreateDNSRecord(zoneID, recordType, name, content, ttl)
	}

	return c.UpdateDNSRecord(zoneID, existing.ID, recordType, name, content, ttl)
}
