// Package registry talks to the Rancher Prime registry (registry.rancher.com).
//
// Everything in rancher-patcher is sourced from the Prime registry: it is the
// only registry that publishes the between-release CVE rebuilds (the
// "-hotfix-*" and "-security*" tags) for Rancher components. The public
// docker.io mirrors only carry the full GA releases, so this package refuses to
// operate against Docker Hub.
package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// DefaultRegistryHost is the Rancher Prime registry.
	DefaultRegistryHost = "registry.rancher.com"
	// RegistryEnv overrides the registry host (must still be a Prime mirror).
	RegistryEnv = "RANCHER_PATCHER_REGISTRY"
)

// dockerHubHosts are explicitly rejected: they do not carry Prime CVE rebuilds.
var dockerHubHosts = map[string]struct{}{
	"docker.io":            {},
	"index.docker.io":      {},
	"registry-1.docker.io": {},
	"registry.docker.io":   {},
}

// Client performs authenticated GET requests against the Prime registry,
// following the Bearer token challenge the registry advertises. It caches a
// token per repository scope for the lifetime of the client.
type Client struct {
	http    *http.Client
	baseURL string
	tokens  map[string]string
}

// NewClient builds a registry client for the configured Prime host.
func NewClient() (*Client, error) {
	baseURL, err := resolveRegistryBaseURL()
	if err != nil {
		return nil, err
	}
	return &Client{
		http:    &http.Client{Timeout: 30 * time.Second},
		baseURL: baseURL,
		tokens:  map[string]string{},
	}, nil
}

// BaseURL returns the resolved Prime registry base URL.
func (c *Client) BaseURL() string { return c.baseURL }

// bearerChallenge holds the fields parsed from a WWW-Authenticate header.
//
// realm:   URL of the token/auth server (whatever the registry advertises)
// service: name of the registry requesting the token
// scope:   permission being requested (e.g. repository:rancher/fleet:pull)
type bearerChallenge struct {
	Realm   string
	Service string
	Scope   string
}

// get performs an authenticated GET for the given registry path (e.g.
// "/v2/rancher/fleet/tags/list?n=100"), retrying once with a Bearer token if
// the registry responds with a 401 challenge. repoScope is the repository the
// request is scoped to, used both for token caching and as a fallback scope.
func (c *Client) get(path, repoScope string, accept []string) ([]byte, http.Header, error) {
	requestURL := c.baseURL + path

	body, header, err := c.do(requestURL, c.tokens[repoScope], accept)
	if err == nil {
		return body, header, nil
	}

	statusErr, ok := err.(httpStatusError)
	if !ok || statusErr.StatusCode != http.StatusUnauthorized {
		return nil, nil, err
	}

	challenge, parseErr := parseBearerChallenge(statusErr.WWWAuthenticate)
	if parseErr != nil {
		return nil, nil, parseErr
	}
	if strings.TrimSpace(challenge.Scope) == "" {
		challenge.Scope = fmt.Sprintf("repository:%s:pull", repoScope)
	}

	token, tokenErr := c.fetchBearerToken(challenge)
	if tokenErr != nil {
		return nil, nil, tokenErr
	}
	c.tokens[repoScope] = token

	return c.do(requestURL, token, accept)
}

func (c *Client) do(requestURL, bearerToken string, accept []string) ([]byte, http.Header, error) {
	request, err := http.NewRequest(http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, nil, err
	}
	if token := strings.TrimSpace(bearerToken); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	for _, a := range accept {
		request.Header.Add("Accept", a)
	}

	response, err := c.http.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()

	bodyBytes, readErr := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if readErr != nil {
		return nil, nil, readErr
	}

	if response.StatusCode != http.StatusOK {
		return nil, nil, httpStatusError{
			StatusCode:      response.StatusCode,
			Body:            strings.TrimSpace(string(bodyBytes[:min(len(bodyBytes), 2048)])),
			WWWAuthenticate: strings.TrimSpace(response.Header.Get("Www-Authenticate")),
		}
	}

	return bodyBytes, response.Header, nil
}

func (c *Client) fetchBearerToken(challenge bearerChallenge) (string, error) {
	authURL, err := url.Parse(challenge.Realm)
	if err != nil {
		return "", fmt.Errorf("invalid registry authorization realm %q: %w", challenge.Realm, err)
	}

	query := authURL.Query()
	if challenge.Service != "" {
		query.Set("service", challenge.Service)
	}
	if challenge.Scope != "" {
		query.Set("scope", challenge.Scope)
	}
	authURL.RawQuery = query.Encode()

	response, err := c.http.Get(authURL.String())
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
		return "", fmt.Errorf("registry token endpoint returned status %d: %s", response.StatusCode, strings.TrimSpace(string(bodyBytes)))
	}

	var payload struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return "", err
	}

	token := strings.TrimSpace(payload.Token)
	if token == "" {
		token = strings.TrimSpace(payload.AccessToken)
	}
	if token == "" {
		return "", fmt.Errorf("registry token endpoint did not return a token")
	}
	return token, nil
}

func parseBearerChallenge(headerValue string) (bearerChallenge, error) {
	trimmed := strings.TrimSpace(headerValue)
	if trimmed == "" {
		return bearerChallenge{}, fmt.Errorf("registry returned unauthorized without a WWW-Authenticate header")
	}

	const prefix = "bearer "
	if !strings.HasPrefix(strings.ToLower(trimmed), prefix) {
		return bearerChallenge{}, fmt.Errorf("unsupported registry auth challenge %q", headerValue)
	}

	challenge := bearerChallenge{}
	for _, part := range strings.Split(strings.TrimSpace(trimmed[len(prefix):]), ",") {
		key, value, found := strings.Cut(strings.TrimSpace(part), "=")
		if !found {
			continue
		}
		decoded := strings.Trim(strings.TrimSpace(value), "\"")
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "realm":
			challenge.Realm = decoded
		case "service":
			challenge.Service = decoded
		case "scope":
			challenge.Scope = decoded
		}
	}

	if challenge.Realm == "" {
		return bearerChallenge{}, fmt.Errorf("registry authorization challenge did not include a realm")
	}
	return challenge, nil
}

// resolveRegistryBaseURL resolves and validates the Prime registry base URL,
// refusing Docker Hub hosts.
func resolveRegistryBaseURL() (string, error) {
	raw := strings.TrimSpace(os.Getenv(RegistryEnv))
	if raw == "" {
		raw = DefaultRegistryHost
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid %s value %q: %w", RegistryEnv, raw, err)
	}

	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	if scheme != "https" && scheme != "http" {
		return "", fmt.Errorf("invalid %s value %q: scheme must be http or https", RegistryEnv, raw)
	}

	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "" {
		return "", fmt.Errorf("invalid %s value %q: missing registry host", RegistryEnv, raw)
	}
	if _, isDockerHub := dockerHubHosts[host]; isDockerHub {
		return "", fmt.Errorf(
			"refusing to use Docker Hub (%s): rancher-patcher only works against the Rancher Prime registry (%s), which is the only registry that publishes between-release CVE rebuilds",
			host, DefaultRegistryHost)
	}

	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

type httpStatusError struct {
	StatusCode      int
	Body            string
	WWWAuthenticate string
}

func (err httpStatusError) Error() string {
	if strings.TrimSpace(err.Body) == "" {
		return fmt.Sprintf("registry API returned status %d", err.StatusCode)
	}
	return fmt.Sprintf("registry API returned status %d: %s", err.StatusCode, err.Body)
}
