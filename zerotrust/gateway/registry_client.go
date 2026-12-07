package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var errResourceEndpointNotFound = errors.New("resource endpoint is not registered")

type ResourceEndpoint struct {
	ResourceID string `json:"resource_id"`
	Name       string `json:"name"`
	Endpoint   string `json:"endpoint"`
	BasePath   string `json:"base_path"`
}

func resourceServiceURL() (string, error) {
	value := strings.TrimRight(strings.TrimSpace(os.Getenv("RESOURCE_SERVICE_URL")), "/")
	if value == "" {
		value = "http://localhost:8081"
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("RESOURCE_SERVICE_URL must be a valid http or https service URL")
	}
	return value, nil
}

func getResourceEndpoint(resourceID string) (ResourceEndpoint, error) {
	baseURL, err := resourceServiceURL()
	if err != nil {
		return ResourceEndpoint{}, err
	}
	token := os.Getenv("RESOURCE_INTERNAL_TOKEN")
	if len(token) < 32 {
		return ResourceEndpoint{}, errors.New("RESOURCE_INTERNAL_TOKEN is missing or too short")
	}

	lookupURL := baseURL + "/internal/resources/" + url.PathEscape(resourceID)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, lookupURL, nil)
	if err != nil {
		return ResourceEndpoint{}, fmt.Errorf("create registry request: %w", err)
	}
	req.Header.Set("X-Registry-Token", token)

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ResourceEndpoint{}, fmt.Errorf("resource registry unavailable: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ResourceEndpoint{}, errResourceEndpointNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return ResourceEndpoint{}, fmt.Errorf("resource registry returned status %d", resp.StatusCode)
	}

	var item ResourceEndpoint
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		return ResourceEndpoint{}, fmt.Errorf("decode resource registry response: %w", err)
	}
	if item.ResourceID != resourceID || item.Endpoint == "" || item.BasePath == "" {
		return ResourceEndpoint{}, errors.New("resource registry returned incomplete or mismatched metadata")
	}
	return item, nil
}
