package registry

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// TagKind classifies a Prime registry tag.
type TagKind int

const (
	// KindUnknown is anything we do not recognise as a usable tag.
	KindUnknown TagKind = iota
	// KindRelease is a full GA release, e.g. v0.13.4 or v2.9.7.
	KindRelease
	// KindHotfix is a between-release rebuild, e.g. v0.13.4-hotfix-05d1.7.
	KindHotfix
	// KindSecurity is a security rebuild, e.g. v0.3.10-security1.
	KindSecurity
	// KindPreRelease is an -rc/-alpha/-beta build.
	KindPreRelease
	// KindArchVariant is an arch-specific tag, e.g. v0.13.4-linux-amd64.
	KindArchVariant
)

// ParsedTag is the decomposed form of a registry tag.
type ParsedTag struct {
	Raw   string
	Major int
	Minor int
	Patch int
	// Base is the GA version this tag belongs to, e.g. "v0.13.4".
	Base string
	Kind TagKind
}

var (
	// semverPrefix matches a leading vMAJOR.MINOR.PATCH and captures the remainder.
	semverPrefix = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)(.*)$`)
	archSuffix   = regexp.MustCompile(`-linux-(amd64|arm64|arm|s390x|ppc64le)$`)
)

// ParseTag decomposes a registry tag. ok is false for tags rancher-patcher
// never considers (signatures, attestations, "latest", non-semver).
func ParseTag(tag string) (ParsedTag, bool) {
	name := strings.TrimSpace(tag)
	lower := strings.ToLower(name)

	switch {
	case name == "":
		return ParsedTag{}, false
	case lower == "latest":
		return ParsedTag{}, false
	case strings.HasPrefix(lower, "sha256-"):
		return ParsedTag{}, false
	case strings.HasSuffix(lower, ".sig"), strings.HasSuffix(lower, ".att"):
		return ParsedTag{}, false
	}

	m := semverPrefix.FindStringSubmatch(name)
	if m == nil {
		return ParsedTag{}, false
	}

	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	patch, _ := strconv.Atoi(m[3])
	rest := m[4]

	parsed := ParsedTag{
		Raw:   name,
		Major: major,
		Minor: minor,
		Patch: patch,
		Base:  fmt.Sprintf("v%d.%d.%d", major, minor, patch),
	}

	lowerRest := strings.ToLower(rest)
	switch {
	case rest == "":
		parsed.Kind = KindRelease
	case archSuffix.MatchString(lowerRest):
		parsed.Kind = KindArchVariant
	case strings.HasPrefix(lowerRest, "-hotfix"):
		parsed.Kind = KindHotfix
	case strings.HasPrefix(lowerRest, "-security"):
		parsed.Kind = KindSecurity
	case strings.HasPrefix(lowerRest, "-rc"),
		strings.HasPrefix(lowerRest, "-alpha"),
		strings.HasPrefix(lowerRest, "-beta"):
		parsed.Kind = KindPreRelease
	default:
		parsed.Kind = KindUnknown
	}

	return parsed, true
}

// SameBase reports whether two parsed tags share the same GA base version.
func SameBase(a, b ParsedTag) bool {
	return a.Major == b.Major && a.Minor == b.Minor && a.Patch == b.Patch
}

// SameMinor reports whether two parsed tags share the same major.minor line.
// Patch-level bumps are allowed within a minor line; crossing minor or major
// versions is treated as a full release upgrade, not a patch.
func SameMinor(a, b ParsedTag) bool {
	return a.Major == b.Major && a.Minor == b.Minor
}

// IsPatchCandidate reports whether a tag is a usable patch target: a full
// release or a between-release CVE rebuild (hotfix/security), excluding arch
// variants and pre-releases.
func (p ParsedTag) IsPatchCandidate() bool {
	switch p.Kind {
	case KindRelease, KindHotfix, KindSecurity:
		return true
	default:
		return false
	}
}

// NormalizeBaseTag returns the GA base version string for any recognised tag,
// e.g. "v0.13.4-hotfix-05d1.7" -> "v0.13.4". Returns ("", false) if unparseable.
func NormalizeBaseTag(tag string) (string, bool) {
	parsed, ok := ParseTag(tag)
	if !ok {
		return "", false
	}
	return parsed.Base, true
}
