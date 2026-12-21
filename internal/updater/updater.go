// Package updater configures MyGo signed auto-updates with the tvv.tw GitHub
// mirror in front of GitHub Releases, matching ScriptBoard's update design:
// manifests, archives, and deltas are fetched from the mirror first for
// Chinese locales and verified for exact size and Ed25519 signature before
// falling back to GitHub. mygo.Updater verifies the signature again on install.
package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
)

const (
	Repo         = "mcxen/AcayCut"
	PublicKey    = "TT8yIyb6n12RWejzGkhtMJ5Baea78TIN53vE2eaVwdg=" // = mygo.json updates.publicKey
	Mirror       = "https://tvv.tw/"
	DownloadBase = "https://github.com/" + Repo + "/releases/download/"
	APIBase      = "https://api.github.com/repos/" + Repo + "/"

	SourceAuto   = ""
	SourceGitHub = "github"
	SourceMirror = "tvv"

	manifestSizeLimit = 1 << 20
	prefsFileName     = "updater-source.json"
)

var SourceChoices = []string{SourceAuto, SourceGitHub, SourceMirror}

func SourceName(choice string) string {
	switch choice {
	case SourceGitHub:
		return "GitHub"
	case SourceMirror:
		return "tvv.tw 镜像"
	default:
		return "自动"
	}
}

func VersionString() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return "dev"
}

func isChineseLocale() bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(mygo.App.Locale())), "zh")
}

func prefsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", errors.New("user data directory unavailable")
	}
	return filepath.Join(dir, prefsFileName), nil
}

// LoadSource reads the persisted update source choice, defaulting to SourceAuto.
func LoadSource() string {
	p, err := prefsPath()
	if err != nil {
		return SourceAuto
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return SourceAuto
	}
	var cfg struct {
		Source string `json:"source"`
	}
	if json.Unmarshal(raw, &cfg) != nil {
		return SourceAuto
	}
	switch cfg.Source {
	case SourceGitHub, SourceMirror:
		return cfg.Source
	default:
		return SourceAuto
	}
}

// SaveSource persists the update source choice in the user data directory.
func SaveSource(choice string) error {
	switch choice {
	case SourceAuto, SourceGitHub, SourceMirror:
	default:
		choice = SourceAuto
	}
	p, err := prefsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(struct {
		Source string `json:"source"`
	}{Source: choice})
	if err != nil {
		return err
	}
	return os.WriteFile(p, raw, 0o644)
}

// NewHTTPClient returns the HTTP client passed to mygo.Updater.SetHTTPClient
// so manifest checks and archive downloads share proxy, timeout, and localized
// release notes handling.
func NewHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: localizedUpdateTransport{netproxy.Transport()},
	}
}

// ApplySource points mygo.Updater at the chosen source. SourceAuto uses the
// tvv.tw mirror only for Chinese locales and falls back to GitHub automatically.
func ApplySource(choice string) {
	mygo.Updater.SetHTTPClient(NewHTTPClient())
	useMirror := choice == SourceMirror || (choice == SourceAuto && isChineseLocale())
	if !useMirror {
		mygo.Updater.SetSource(nil)
		return
	}
	mygo.Updater.SetSource(newMirrorSource())
}

type mirrorFile struct {
	size      int64
	signature string
}

type mirrorSource struct {
	target string
	pub    ed25519.PublicKey
	mu     sync.Mutex
	files  map[string]mirrorFile
	get    func(ctx context.Context, url string, timeout time.Duration) (io.ReadCloser, error)
}

func newMirrorSource() *mirrorSource {
	key, _ := base64.StdEncoding.DecodeString(PublicKey)
	return &mirrorSource{
		target: runtime.GOOS + "-" + runtime.GOARCH,
		pub:    ed25519.PublicKey(key),
		files:  map[string]mirrorFile{},
		get:    updateHTTPGet,
	}
}

func updateHTTPGet(ctx context.Context, url string, timeout time.Duration) (io.ReadCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	req.Header.Set("User-Agent", "acaycut/"+VersionString())
	client := NewHTTPClient()
	client.Timeout = 0
	resp, err := client.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		cancel()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return &cancelBody{ReadCloser: resp.Body, cancel: cancel}, nil
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b *cancelBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

func mirrored(url string) string {
	if !strings.HasPrefix(url, DownloadBase) && !strings.HasPrefix(url, APIBase) {
		return ""
	}
	return Mirror + url
}

func (s *mirrorSource) readSmall(ctx context.Context, url string) ([]byte, error) {
	var errs []error
	candidates := []string{url}
	if m := mirrored(url); m != "" {
		candidates = []string{m, url}
	}
	for _, u := range candidates {
		body, err := s.get(ctx, u, 20*time.Second)
		if err == nil {
			var b []byte
			b, err = io.ReadAll(io.LimitReader(body, manifestSizeLimit))
			body.Close()
			if err == nil && json.Valid(b) {
				return b, nil
			}
			if err == nil {
				err = fmt.Errorf("%s: not JSON", u)
			}
		}
		log.Printf("acaycut: update: %v", err)
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}

func (s *mirrorSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	api := APIBase + "releases/latest"
	if prereleases {
		api = APIBase + "releases?per_page=20"
	}
	b, err := s.readSmall(ctx, api)
	if err != nil {
		return nil, err
	}
	tag := extractReleaseTag(b, prereleases)
	if tag == "" || strings.ContainsAny(tag, "/?#") {
		return nil, errors.New("update: no published app release")
	}
	b, err = s.readSmall(ctx, DownloadBase+tag+"/update-"+s.target+".json")
	if err != nil {
		return nil, err
	}
	var m struct {
		URL       string `json:"url"`
		Size      int64  `json:"size"`
		Signature string `json:"signature"`
		Deltas    []struct {
			URL       string `json:"url"`
			Size      int64  `json:"size"`
			Signature string `json:"signature"`
		} `json:"deltas"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.files = map[string]mirrorFile{m.URL: {size: m.Size, signature: m.Signature}}
	for _, d := range m.Deltas {
		s.files[d.URL] = mirrorFile{size: d.Size, signature: d.Signature}
	}
	s.mu.Unlock()
	return io.NopCloser(bytes.NewReader(b)), nil
}

func extractReleaseTag(body []byte, prereleases bool) string {
	if !prereleases {
		var one struct {
			Tag string `json:"tag_name"`
		}
		if json.Unmarshal(body, &one) == nil && strings.HasPrefix(one.Tag, "v") {
			return one.Tag
		}
		return ""
	}
	var list []struct {
		Tag   string `json:"tag_name"`
		Draft bool   `json:"draft"`
	}
	if json.Unmarshal(body, &list) == nil {
		for _, item := range list {
			if !item.Draft && strings.HasPrefix(item.Tag, "v") {
				return item.Tag
			}
		}
	}
	return ""
}

func (s *mirrorSource) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	s.mu.Lock()
	want, known := s.files[url]
	s.mu.Unlock()
	if m := mirrored(url); known && m != "" {
		f, err := s.fetchVerified(ctx, m, want)
		if err == nil {
			return f, nil
		}
		log.Printf("acaycut: update: mirror failed, using GitHub: %v", err)
	}
	return s.get(ctx, url, 30*time.Minute)
}

func (s *mirrorSource) fetchVerified(ctx context.Context, url string, want mirrorFile) (io.ReadCloser, error) {
	if want.size <= 0 {
		return nil, fmt.Errorf("%s: invalid expected size %d", url, want.size)
	}
	body, err := s.get(ctx, url, 15*time.Minute)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	f, err := os.CreateTemp("", "acaycut-update-*")
	if err != nil {
		return nil, err
	}
	fail := func(err error) (io.ReadCloser, error) {
		f.Close()
		os.Remove(f.Name())
		return nil, err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, sum), io.LimitReader(body, want.size+1))
	if err != nil {
		return fail(err)
	}
	if n != want.size {
		return fail(fmt.Errorf("%s: %d bytes, want %d", url, n, want.size))
	}
	sig, err := base64.StdEncoding.DecodeString(want.signature)
	if err != nil || len(s.pub) != ed25519.PublicKeySize || !ed25519.Verify(s.pub, sum.Sum(nil), sig) {
		return fail(fmt.Errorf("%s: bad signature", url))
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return fail(err)
	}
	return &tempFile{f}, nil
}

type tempFile struct{ *os.File }

func (t *tempFile) Close() error {
	err := t.File.Close()
	os.Remove(t.File.Name())
	return err
}

type localizedUpdateTransport struct {
	http.RoundTripper
}

func (t localizedUpdateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.RoundTripper.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return resp, err
	}
	original := req
	for original.Response != nil && original.Response.Request != nil {
		original = original.Response.Request
	}
	url := strings.TrimPrefix(original.URL.String(), Mirror)
	name := path.Base(original.URL.Path)
	if !strings.HasPrefix(url, DownloadBase) || !strings.HasPrefix(name, "update-") || !strings.HasSuffix(name, ".json") {
		return resp, nil
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, manifestSizeLimit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > manifestSizeLimit {
		return nil, fmt.Errorf("update manifest exceeds %d bytes", manifestSizeLimit)
	}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("invalid update manifest: %w", err)
	}
	if encoded, ok := manifest["notes"]; ok {
		var notes string
		if json.Unmarshal(encoded, &notes) == nil {
			manifest["notes"], _ = json.Marshal(selectLocalizedReleaseNotes(notes, mygo.App.Locale()))
		}
	}
	localized, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(localized))
	resp.ContentLength = int64(len(localized))
	resp.Header.Del("Content-Length")
	return resp, nil
}

func selectLocalizedReleaseNotes(notes, language string) string {
	if strings.TrimSpace(notes) == "" {
		return notes
	}
	wanted := releaseNotesLanguage(language)
	type section struct {
		language string
		lines    []string
	}
	var sections []section
	current := -1
	for _, line := range strings.Split(strings.ReplaceAll(notes, "\r\n", "\n"), "\n") {
		if current >= 0 && strings.HasPrefix(line, "## ") {
			break
		}
		if sectionLanguage := releaseNotesHeadingLanguage(line); sectionLanguage != "" {
			sections = append(sections, section{language: sectionLanguage})
			current = len(sections) - 1
			continue
		}
		if current >= 0 {
			sections[current].lines = append(sections[current].lines, line)
		}
	}
	if len(sections) == 0 {
		return strings.TrimSpace(notes)
	}
	for _, candidateLang := range []string{wanted, "en", ""} {
		for _, candidate := range sections {
			if candidate.language == candidateLang || candidateLang == "" {
				if text := strings.TrimSpace(strings.Join(candidate.lines, "\n")); text != "" {
					return text
				}
			}
		}
	}
	return ""
}

func releaseNotesLanguage(language string) string {
	tag := strings.ToLower(strings.TrimSpace(language))
	switch {
	case strings.HasPrefix(tag, "zh"):
		return "zh"
	case strings.HasPrefix(tag, "ja"):
		return "ja"
	case strings.HasPrefix(tag, "ru"):
		return "ru"
	default:
		return "en"
	}
}

func releaseNotesHeadingLanguage(line string) string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "### ") {
		return ""
	}
	title := strings.TrimSpace(strings.TrimPrefix(line, "### "))
	switch strings.ToLower(title) {
	case "简体中文", "中文", "zh", "zh-hans", "zh-cn":
		return "zh"
	case "日本語", "日文", "japanese", "ja":
		return "ja"
	case "русский", "russian", "ru":
		return "ru"
	case "english", "英文", "en":
		return "en"
	default:
		return ""
	}
}
