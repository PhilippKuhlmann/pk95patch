// Package registry asks container registries (Docker Hub, ghcr.io, quay.io, …) for the
// current digest of an image tag – with HEAD requests, which Docker Hub does not count against
// its pull limit. Only anonymous access: private images report ErrAuth.
package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Errors that tell why an image cannot be checked.
var (
	ErrPinned = errors.New("per Digest festgelegt")
	ErrAuth   = errors.New("Registry verlangt eine Anmeldung")
	// ErrUnreachable: no answer at all; asking for the next image would only wait again.
	ErrUnreachable = errors.New("Registry nicht erreichbar")
)

// digestRe: the header comes from a server a client may have named; only a digest is kept.
var digestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// noAnswer marks the error of a request that got no answer (a refused address keeps its own text).
func noAnswer(err error) error {
	if errors.Is(err, ErrInternal) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrUnreachable, err)
}

// Ref is a parsed image reference.
type Ref struct {
	Registry string // host, e.g. registry-1.docker.io, ghcr.io
	Repo     string // e.g. library/nginx
	Tag      string
}

// Parts of a reference as the distribution specification allows them: the names come from the
// clients and become part of a URL.
var (
	hostRe = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?|\[[0-9A-Fa-f:.]{2,45}\])(:[0-9]{1,5})?$`)
	repoRe = regexp.MustCompile(`^[a-z0-9]+([._-]+[a-z0-9]+)*(/[a-z0-9]+([._-]+[a-z0-9]+)*)*$`)
	tagRe  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
)

// Parse splits an image reference like "nginx", "nginx:1.27", "ghcr.io/owner/app:v2" or
// "localhost:5000/app". References pinned by digest return ErrPinned.
func Parse(image string) (Ref, error) {
	if strings.Contains(image, "@") {
		return Ref{}, ErrPinned
	}
	if image == "" || strings.ContainsAny(image, " \t") {
		return Ref{}, fmt.Errorf("ungültiges Image %q", image)
	}
	reg, rest := "docker.io", image
	if i := strings.Index(image, "/"); i > 0 {
		first := image[:i]
		if strings.ContainsAny(first, ".:") || first == "localhost" {
			reg, rest = first, image[i+1:]
		}
	}
	tag := "latest"
	if i := strings.LastIndex(rest, ":"); i > 0 && !strings.Contains(rest[i:], "/") {
		rest, tag = rest[:i], rest[i+1:]
	}
	if reg == "docker.io" {
		reg = "registry-1.docker.io"
		if !strings.Contains(rest, "/") {
			rest = "library/" + rest
		}
	}
	if !hostRe.MatchString(reg) || len(rest) > 255 || !repoRe.MatchString(rest) || !tagRe.MatchString(tag) {
		return Ref{}, fmt.Errorf("ungültiges Image %q", image)
	}
	return Ref{Registry: reg, Repo: rest, Tag: tag}, nil
}

// Key is the reference in a normalized form (for caches and comparisons).
func (r Ref) Key() string { return r.Registry + "/" + r.Repo + ":" + r.Tag }

var accept = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.docker.distribution.manifest.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
}, ", ")

// Client resolves digests (New: with the address guard).
type Client struct {
	HTTP *http.Client
	// Scheme is "https" (tests use "http").
	Scheme string

	internal []string // listed internal registries
}

// Digest returns the digest ("sha256:…") the registry currently serves for the tag.
func (c *Client) Digest(ctx context.Context, image string) (string, error) {
	ref, err := Parse(image)
	if err != nil {
		return "", err
	}
	u, ctx := c.address(ctx, ref, "manifests", ref.Tag)
	token := ""
	for try := 0; try < 2; try++ {
		d, resp, err := c.fetch(ctx, http.MethodHead, u, token)
		if err != nil {
			return "", err
		}
		if resp.StatusCode == http.StatusOK && d == "" {
			// no digest header on HEAD: GET and hash the manifest
			if d, resp, err = c.fetch(ctx, http.MethodGet, u, token); err != nil {
				return "", err
			}
		}
		switch resp.StatusCode {
		case http.StatusOK:
			return d, nil
		case http.StatusUnauthorized:
			if token != "" {
				return "", ErrAuth
			}
			if token, err = c.token(ctx, resp.Header.Get("Www-Authenticate")); err != nil {
				return "", err
			}
		case http.StatusForbidden:
			return "", ErrAuth
		case http.StatusNotFound:
			return "", fmt.Errorf("Tag %s nicht gefunden", ref.Tag)
		default:
			return "", fmt.Errorf("Registry %s antwortet %d", ref.Registry, resp.StatusCode)
		}
	}
	return "", ErrAuth
}

// address is the URL of a manifest (by tag or digest) or blob; the context says whether the
// registry is a listed internal one.
func (c *Client) address(ctx context.Context, ref Ref, kind, name string) (string, context.Context) {
	scheme := c.Scheme
	if scheme == "" {
		scheme = "https"
	}
	if slices.Contains(c.internal, strings.ToLower(ref.Registry)) {
		ctx = context.WithValue(ctx, internalKey{}, true)
	}
	return fmt.Sprintf("%s://%s/v2/%s/%s/%s", scheme, ref.Registry, ref.Repo, kind, url.PathEscape(name)), ctx
}

// fetch requests the manifest; the digest comes from the header (GET: else the body's hash).
func (c *Client) fetch(ctx context.Context, method, u, token string) (string, *http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Accept", accept)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", nil, noAnswer(err)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	d := resp.Header.Get("Docker-Content-Digest")
	if !digestRe.MatchString(d) {
		d = ""
	}
	if d == "" && method == http.MethodGet && resp.StatusCode == http.StatusOK {
		sum := sha256.Sum256(body)
		d = "sha256:" + hex.EncodeToString(sum[:])
	}
	return d, resp, nil
}

// token gets an anonymous bearer token from the realm a 401 named.
func (c *Client) token(ctx context.Context, challenge string) (string, error) {
	if !strings.HasPrefix(strings.ToLower(challenge), "bearer ") {
		return "", ErrAuth
	}
	params := map[string]string{}
	for _, part := range splitParams(challenge[len("bearer "):]) {
		if k, v, ok := strings.Cut(part, "="); ok {
			params[strings.ToLower(strings.TrimSpace(k))] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	realm := params["realm"]
	if realm == "" {
		return "", ErrAuth
	}
	q := url.Values{}
	if s := params["service"]; s != "" {
		q.Set("service", s)
	}
	if s := params["scope"]; s != "" {
		q.Set("scope", s)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, realm+"?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", noAnswer(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", ErrAuth
	}
	var t struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&t); err != nil {
		return "", err
	}
	if t.Token != "" {
		return t.Token, nil
	}
	if t.AccessToken != "" {
		return t.AccessToken, nil
	}
	return "", ErrAuth
}

// splitParams splits `a="x,y",b="z"` at the commas outside quotes.
func splitParams(s string) []string {
	var out []string
	var cur strings.Builder
	quoted := false
	for _, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
			cur.WriteRune(r)
		case r == ',' && !quoted:
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
