package registry

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	mtOCIIndex        = "application/vnd.oci.image.index.v1+json"
	mtDockerList      = "application/vnd.docker.distribution.manifest.list.v2+json"
	mtOCIManifest     = "application/vnd.oci.image.manifest.v1+json"
	mtDockerManifest  = "application/vnd.docker.distribution.manifest.v2+json"
	preferredPlatform = "linux/amd64"
)

var manifestAccept = []string{mtOCIIndex, mtDockerList, mtOCIManifest, mtDockerManifest}

type descriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Platform  struct {
		Architecture string `json:"architecture"`
		OS           string `json:"os"`
	} `json:"platform"`
}

type manifestDoc struct {
	MediaType string       `json:"mediaType"`
	Manifests []descriptor `json:"manifests"` // present for index/list
	Config    descriptor   `json:"config"`    // present for image manifest
}

type imageConfig struct {
	Created string `json:"created"`
}

// ResolveCreated returns the build/creation timestamp of an image tag, read
// from its image config blob's "created" field. For multi-arch tags it follows
// the linux/amd64 child manifest (falling back to the first child).
//
// This is the Prime-registry analogue of RKE2's build-date-in-tag: it gives the
// real date a release or hotfix image was produced, which anchors the 45-day
// patch window.
func (c *Client) ResolveCreated(repository, tag string) (time.Time, error) {
	repoPath, err := normalizeRepositoryPath(repository)
	if err != nil {
		return time.Time{}, err
	}

	manifestDigest, err := c.resolveImageManifestDigest(repoPath, tag)
	if err != nil {
		return time.Time{}, err
	}

	configDigest, err := c.resolveConfigDigest(repoPath, manifestDigest)
	if err != nil {
		return time.Time{}, err
	}

	body, _, err := c.get(blobPath(repoPath, configDigest), repoPath, []string{"application/json"})
	if err != nil {
		return time.Time{}, fmt.Errorf("fetching image config for %s:%s: %w", repository, tag, err)
	}

	var cfg imageConfig
	if err := json.Unmarshal(body, &cfg); err != nil {
		return time.Time{}, err
	}
	if strings.TrimSpace(cfg.Created) == "" {
		return time.Time{}, fmt.Errorf("image config for %s:%s has no created timestamp", repository, tag)
	}

	created, err := time.Parse(time.RFC3339Nano, cfg.Created)
	if err != nil {
		return time.Time{}, fmt.Errorf("parsing created timestamp %q for %s:%s: %w", cfg.Created, repository, tag, err)
	}
	return created.UTC(), nil
}

// resolveImageManifestDigest returns the digest of a concrete image manifest
// (not an index) for the given reference, resolving multi-arch indexes.
func (c *Client) resolveImageManifestDigest(repoPath, reference string) (string, error) {
	body, _, err := c.get(manifestPath(repoPath, reference), repoPath, manifestAccept)
	if err != nil {
		return "", fmt.Errorf("fetching manifest for %s:%s: %w", repoPath, reference, err)
	}

	var doc manifestDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", err
	}

	// Concrete image manifest: it has a config descriptor.
	if doc.Config.Digest != "" {
		// reference itself resolves to an image manifest; return its digest by
		// re-fetching via the digest is unnecessary, the config is already here.
		return reference, nil
	}

	if len(doc.Manifests) == 0 {
		return "", fmt.Errorf("manifest for %s:%s has neither config nor child manifests", repoPath, reference)
	}

	chosen := doc.Manifests[0]
	for _, child := range doc.Manifests {
		if strings.EqualFold(child.Platform.OS+"/"+child.Platform.Architecture, preferredPlatform) {
			chosen = child
			break
		}
	}
	return chosen.Digest, nil
}

// resolveConfigDigest fetches an image manifest by digest (or tag, when the tag
// already pointed at a concrete manifest) and returns its config digest.
func (c *Client) resolveConfigDigest(repoPath, reference string) (string, error) {
	body, _, err := c.get(manifestPath(repoPath, reference), repoPath, manifestAccept)
	if err != nil {
		return "", fmt.Errorf("fetching image manifest for %s@%s: %w", repoPath, reference, err)
	}
	var doc manifestDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return "", err
	}
	if doc.Config.Digest == "" {
		return "", fmt.Errorf("image manifest for %s@%s has no config digest", repoPath, reference)
	}
	return doc.Config.Digest, nil
}

func manifestPath(repoPath, reference string) string {
	return fmt.Sprintf("/v2/%s/manifests/%s", escapeRepositoryPath(repoPath), reference)
}

func blobPath(repoPath, digest string) string {
	return fmt.Sprintf("/v2/%s/blobs/%s", escapeRepositoryPath(repoPath), digest)
}
