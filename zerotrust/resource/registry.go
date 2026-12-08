package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// RegisteredResource maps a Blockchain Resource ID to an internal service URL
// and the path prefix served by that service. Registration itself is local to
// this service and does not submit any Blockchain transaction.
type RegisteredResource struct {
	ResourceID string    `json:"resource_id"`
	Name       string    `json:"name"`
	Endpoint   string    `json:"endpoint"`
	BasePath   string    `json:"base_path"`
	CreatedAt  time.Time `json:"created_at"`
}

type ResourceRegistry struct {
	mu      sync.RWMutex
	file    string
	entries map[string]RegisteredResource
}

var resourceIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

func newResourceRegistry(file string) (*ResourceRegistry, error) {
	if file == "" {
		file = "data/resources.json"
	}

	registry := &ResourceRegistry{
		file:    file,
		entries: make(map[string]RegisteredResource),
	}

	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(file), 0750); err != nil {
			return nil, fmt.Errorf("create registry directory: %w", err)
		}
		if err := registry.persistLocked(); err != nil {
			return nil, err
		}
		return registry, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read resource registry: %w", err)
	}

	var entries []RegisteredResource
	if len(data) > 0 {
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, fmt.Errorf("parse resource registry: %w", err)
		}
	}
	for _, entry := range entries {
		registry.entries[entry.ResourceID] = entry
	}
	return registry, nil
}

func (r *ResourceRegistry) List() []RegisteredResource {
	r.mu.RLock()
	defer r.mu.RUnlock()

	items := make([]RegisteredResource, 0, len(r.entries))
	for _, item := range r.entries {
		items = append(items, item)
	}
	return items
}

func (r *ResourceRegistry) Get(resourceID string) (RegisteredResource, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	item, ok := r.entries[resourceID]
	return item, ok
}

func (r *ResourceRegistry) Add(item RegisteredResource) error {
	if !resourceIDPattern.MatchString(item.ResourceID) {
		return errors.New("resource_id must contain only letters, numbers, dot, underscore or hyphen")
	}
	if strings.TrimSpace(item.Name) == "" || len(item.Name) > 120 {
		return errors.New("name is required and must be at most 120 characters")
	}
	if err := validateServiceEndpoint(item.Endpoint); err != nil {
		return err
	}
	if err := validateBasePath(item.BasePath); err != nil {
		return err
	}

	item.ResourceID = strings.TrimSpace(item.ResourceID)
	item.Name = strings.TrimSpace(item.Name)
	item.Endpoint = strings.TrimRight(strings.TrimSpace(item.Endpoint), "/")
	if item.Endpoint == "" {
		return errors.New("endpoint is required")
	}
	item.BasePath = strings.TrimSuffix(strings.TrimSpace(item.BasePath), "/")
	if item.BasePath == "" {
		item.BasePath = "/"
	}
	item.CreatedAt = time.Now().UTC()

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.entries[item.ResourceID]; exists {
		return errors.New("resource_id already registered")
	}
	r.entries[item.ResourceID] = item
	if err := r.persistLocked(); err != nil {
		delete(r.entries, item.ResourceID)
		return err
	}
	return nil
}

func validateServiceEndpoint(raw string) error {
	u, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("endpoint must be a valid http:// or https:// service URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return errors.New("endpoint must contain only scheme, host and optional port; use Base Path for routes")
	}
	return nil
}

func validateBasePath(value string) error {
	value = strings.TrimSpace(value)
	if value == "" || !strings.HasPrefix(value, "/") || strings.Contains(value, "?") || strings.Contains(value, "#") || strings.Contains(value, "\\") {
		return errors.New("base_path must be an absolute URL path, for example /documents/doc-001")
	}
	decoded, err := url.PathUnescape(value)
	if err != nil || strings.Contains(decoded, "..") || path.Clean(decoded) != decoded {
		return errors.New("base_path contains an invalid or traversal path")
	}
	return nil
}

func (r *ResourceRegistry) persistLocked() error {
	items := make([]RegisteredResource, 0, len(r.entries))
	for _, item := range r.entries {
		items = append(items, item)
	}
	data, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return fmt.Errorf("encode resource registry: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(r.file), 0750); err != nil {
		return fmt.Errorf("create registry directory: %w", err)
	}
	tmp := r.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return fmt.Errorf("write resource registry: %w", err)
	}
	if err := os.Rename(tmp, r.file); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace resource registry: %w", err)
	}
	return nil
}
