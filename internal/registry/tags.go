package registry

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const defaultPageSize = 200

type tagsPage struct {
	Tags []string `json:"tags"`
}

// ListTags returns up to limit raw tag names for the repository, newest pages
// first as the registry returns them, following pagination Link headers.
func (c *Client) ListTags(repository string, limit int) ([]string, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("limit must be greater than zero")
	}
	repoPath, err := normalizeRepositoryPath(repository)
	if err != nil {
		return nil, err
	}

	pageSize := defaultPageSize
	if limit < pageSize {
		pageSize = limit
	}

	next := fmt.Sprintf("/v2/%s/tags/list?n=%d", escapeRepositoryPath(repoPath), pageSize)
	tags := make([]string, 0, limit)
	seen := make(map[string]struct{}, limit)
	accept := []string{"application/json"}

	for next != "" && len(tags) < limit {
		body, header, err := c.get(next, repoPath, accept)
		if err != nil {
			return nil, err
		}

		var page tagsPage
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, err
		}
		for _, name := range page.Tags {
			if _, dup := seen[name]; dup {
				continue
			}
			seen[name] = struct{}{}
			tags = append(tags, name)
			if len(tags) == limit {
				break
			}
		}

		next, err = nextPagePath(header.Get("Link"))
		if err != nil {
			return nil, err
		}
	}

	if len(tags) == 0 {
		return nil, fmt.Errorf("no tags found for repository %q", repository)
	}
	return tags, nil
}

// ListParsedTags returns parsed, recognised tags for the repository.
func (c *Client) ListParsedTags(repository string, limit int) ([]ParsedTag, error) {
	raw, err := c.ListTags(repository, limit)
	if err != nil {
		return nil, err
	}
	parsed := make([]ParsedTag, 0, len(raw))
	for _, name := range raw {
		if p, ok := ParseTag(name); ok {
			parsed = append(parsed, p)
		}
	}
	return parsed, nil
}

func nextPagePath(linkHeader string) (string, error) {
	if strings.TrimSpace(linkHeader) == "" {
		return "", nil
	}
	start := strings.Index(linkHeader, "<")
	end := strings.Index(linkHeader, ">")
	if start < 0 || end <= start+1 {
		return "", fmt.Errorf("invalid Link header for tags pagination: %q", linkHeader)
	}
	next := strings.TrimSpace(linkHeader[start+1 : end])
	if next == "" {
		return "", nil
	}
	parsed, err := url.Parse(next)
	if err != nil {
		return "", fmt.Errorf("invalid next tags URL %q: %w", next, err)
	}
	// We only need the path+query relative to the registry base URL.
	path := parsed.Path
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}
	return path, nil
}

func normalizeRepositoryPath(repository string) (string, error) {
	trimmed := strings.Trim(strings.TrimSpace(repository), "/")
	if trimmed == "" {
		return "", fmt.Errorf("repository %q must be in the format <namespace>/<repo>", repository)
	}
	parts := strings.Split(trimmed, "/")
	if len(parts) < 2 {
		return "", fmt.Errorf("repository %q must be in the format <namespace>/<repo>", repository)
	}
	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			return "", fmt.Errorf("repository %q must be in the format <namespace>/<repo>", repository)
		}
	}
	return trimmed, nil
}

func escapeRepositoryPath(repository string) string {
	parts := strings.Split(repository, "/")
	escaped := make([]string, 0, len(parts))
	for _, part := range parts {
		escaped = append(escaped, url.PathEscape(part))
	}
	return strings.Join(escaped, "/")
}
