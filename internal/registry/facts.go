package registry

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Facts are what an image says about itself. Everything comes from the image and may be wrong or
// missing: for display only.
type Facts struct {
	Version string `json:"version,omitempty"`
	Created int64  `json:"created,omitempty"` // when it was built (unix; 0 = unknown or not real)
}

// Keys an image names its version with. Environment variables count when they belong to the
// program of the image: NODE_VERSION in an image that only builds on node says nothing about it.
const (
	LabelVersion = "org.opencontainers.image.version"
	LabelRefName = "org.opencontainers.image.ref.name"
	LabelSchema  = "org.label-schema.version"
)

var (
	versionRe = regexp.MustCompile(`^[vV]?[0-9][A-Za-z0-9._+~-]{0,63}$`)
	nameRe    = regexp.MustCompile(`[^A-Z0-9]+`)
	// ubuntuRe: the label an image built on ubuntu inherits, often without the one that names ubuntu.
	ubuntuRe = regexp.MustCompile(`^[1-9][0-9]\.(04|10)$`)
	// envAlias: images whose variable is not named like the image.
	envAlias = map[string]string{"postgres": "PG", "node": "NODE", "httpd": "HTTPD", "mongo": "MONGO", "golang": "GOLANG"}
)

// MakeFacts picks the version from an image's labels and NAME_VERSION variables (keys: the label
// names above and variable names) – the same rule for the local image (reported by the client) and
// the one of the registry. created is the image's RFC 3339 time.
func MakeFacts(image string, kv map[string]string, created string) Facts {
	var f Facts
	if t, err := time.Parse(time.RFC3339Nano, created); err == nil && t.Year() >= 2014 && t.Before(time.Now().Add(48*time.Hour)) {
		f.Created = t.Unix() // reproducible builds carry 1970 or 1980
	}
	image, _, _ = strings.Cut(image, "@")
	ref, err := Parse(image)
	if err != nil {
		return f
	}
	base := ref.Repo[strings.LastIndex(ref.Repo, "/")+1:]
	label := kv[LabelVersion]
	if base != "ubuntu" && (kv[LabelRefName] == "ubuntu" || ubuntuRe.MatchString(label)) {
		label = ""
	}
	env := nameRe.ReplaceAllString(strings.ToUpper(base), "_")
	for _, v := range []string{kv[cmp.Or(envAlias[base], env)+"_VERSION"], label, kv[LabelSchema]} {
		if versionRe.MatchString(v) {
			f.Version = strings.TrimLeft(v, "vV")
			break
		}
	}
	return f
}

// Facts reads the version and build time of the image with this digest (from Digest). All answers
// are checked against their digest. Docker Hub counts it as a pull: ask only for images that are
// shown as new, and keep the answer (a digest never changes its content).
func (c *Client) Facts(ctx context.Context, image, digest string) (Facts, error) {
	ref, err := Parse(image)
	if err != nil {
		return Facts{}, err
	}
	s := &session{c: c, ref: ref}
	var m struct {
		Manifests []platform `json:"manifests"`
		Config    struct {
			Digest string `json:"digest"`
		} `json:"config"`
	}
	if err := s.get(ctx, "manifests", digest, &m); err != nil {
		return Facts{}, err
	}
	if len(m.Manifests) > 0 { // one image per platform: they carry the same version
		i := slices.IndexFunc(m.Manifests, func(x platform) bool { return x.Platform.OS == "linux" && x.Platform.Arch == "amd64" })
		if err := s.get(ctx, "manifests", m.Manifests[max(i, 0)].Digest, &m); err != nil {
			return Facts{}, err
		}
	}
	var conf struct {
		Created string `json:"created"`
		Config  struct {
			Labels map[string]string `json:"Labels"`
			Env    []string          `json:"Env"`
		} `json:"config"`
	}
	if err := s.get(ctx, "blobs", m.Config.Digest, &conf); err != nil {
		return Facts{}, err
	}
	kv := map[string]string{}
	for _, e := range conf.Config.Env {
		if k, v, ok := strings.Cut(e, "="); ok {
			kv[k] = v
		}
	}
	for _, k := range []string{LabelVersion, LabelRefName, LabelSchema} {
		kv[k] = conf.Config.Labels[k]
	}
	return MakeFacts(image, kv, conf.Created), nil
}

// platform is an entry of an image index.
type platform struct {
	Digest   string `json:"digest"`
	Platform struct {
		OS   string `json:"os"`
		Arch string `json:"architecture"`
	} `json:"platform"`
}

// session reads several objects of one repository with one token.
type session struct {
	c     *Client
	ref   Ref
	token string
}

// get reads a manifest or blob by its digest, checks it and decodes it.
func (s *session) get(ctx context.Context, kind, digest string, out any) error {
	if !digestRe.MatchString(digest) {
		return errors.New("Registry nennt keinen gültigen Digest")
	}
	u, ctx := s.c.address(ctx, s.ref, kind, digest)
	for range 2 {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		if kind == "manifests" {
			req.Header.Set("Accept", accept)
		}
		if s.token != "" {
			req.Header.Set("Authorization", "Bearer "+s.token)
		}
		resp, err := s.c.HTTP.Do(req)
		if err != nil {
			return noAnswer(err)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusUnauthorized && s.token == "":
			if s.token, err = s.c.token(ctx, resp.Header.Get("Www-Authenticate")); err != nil {
				return err
			}
			continue
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			return ErrAuth
		case resp.StatusCode != http.StatusOK:
			return fmt.Errorf("Registry %s antwortet %d", s.ref.Registry, resp.StatusCode)
		case err != nil:
			return noAnswer(err)
		}
		if sum := sha256.Sum256(body); "sha256:"+hex.EncodeToString(sum[:]) != digest {
			return errors.New("Antwort der Registry passt nicht zum Digest")
		}
		return json.Unmarshal(body, out)
	}
	return ErrAuth
}
