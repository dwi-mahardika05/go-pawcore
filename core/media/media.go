// Package media is the business logic of files: the file manager (file:manage) and the upload of
// landing page images into a publicly readable bucket, so they need no presigned URL.
package media

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/core/acl"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

const (
	permFileManage = "file:manage"
	publicPrefix   = "public/" // the only anonymously readable folder
	landingPrefix  = publicPrefix + "landing/"
	keepFile       = ".keep" // object storage has no empty folders
	MaxImageBytes  = 50 << 20
	MaxFileBytes   = 50 << 20
)

// Files is the port to the file service (external/fileservice).
type Files interface {
	Do(ctx context.Context, method, path string, query url.Values, body any) (json.RawMessage, error)
	Upload(ctx context.Context, bucket, key, contentType string, content []byte) (publicURL string, err error)
}

type Auditor interface {
	Record(ctx context.Context, actorID, action, entityType, entityID string, meta map[string]any)
}

type Config struct{ PublicBucket string }

type Service struct {
	files Files
	audit Auditor
	cfg   Config

	mu    sync.Mutex
	ready bool // the public folder has been published
}

func NewService(files Files, audit Auditor, cfg Config) *Service {
	return &Service{files: files, audit: audit, cfg: cfg}
}

var imageTypes = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp", "image/x-icon": ".ico",
}

func canEditImages(p user.Principal) bool {
	return p.Can("setting:manage") || p.Can("page:manage") || p.Can(permFileManage)
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slug keeps the file name readable in the picker ("Foto Kantor.JPG" -> "foto-kantor").
func slug(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	s := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(strings.TrimSuffix(name, path.Ext(name))), "-"), "-")
	if len(s) > 60 {
		s = s[:60]
	}
	if s == "" {
		return "gambar"
	}
	return s
}

// Library lists the public folder for the image picker. Whoever may upload images may browse it;
// the listing can never leave public/.
func (s *Service) Library(ctx context.Context, p user.Principal, folder string, q url.Values) (json.RawMessage, error) {
	if !canEditImages(p) {
		return nil, constants.ErrForbidden
	}
	if strings.Contains(folder, "..") {
		return nil, validate.Invalid("invalid folder")
	}
	if err := s.ensurePublic(ctx); err != nil {
		return nil, err
	}
	if folder = strings.Trim(folder, "/"); folder != "" {
		folder += "/"
	}
	q.Set("prefix", publicPrefix+folder)
	return s.files.Do(ctx, http.MethodGet, "/api/v1/buckets/"+url.PathEscape(s.cfg.PublicBucket)+"/files", q, nil)
}

// UploadImage stores a landing page image and returns its permanent public URL. Anyone who may
// edit the site or its pages may do this.
func (s *Service) UploadImage(ctx context.Context, p user.Principal, name string, content []byte) (string, error) {
	if !canEditImages(p) {
		return "", constants.ErrForbidden
	}
	contentType := http.DetectContentType(content) // the client's claim is not trusted
	ext, ok := imageTypes[contentType]
	if !ok || len(content) > MaxImageBytes {
		return "", validate.Invalid("only JPEG, PNG, GIF, WebP or ICO images up to 50 MB")
	}
	if err := s.ensurePublic(ctx); err != nil {
		return "", err
	}
	key := landingPrefix + slug(name) + "-" + uuid.NewString()[:8] + ext
	publicURL, err := s.files.Upload(ctx, s.cfg.PublicBucket, key, contentType, content)
	if err != nil {
		return "", err
	}
	if publicURL == "" {
		s.mu.Lock()
		s.ready = false // someone made the folder private: publish it again next time
		s.mu.Unlock()
		return "", validate.Invalid("the image was stored but is not public, please upload it again")
	}
	s.audit.Record(context.WithoutCancel(ctx), p.UserID, "media.upload", "file", "", map[string]any{"key": key})
	return publicURL, nil
}

func (s *Service) ensurePublic(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready {
		return nil
	}
	// Buckets are created by the owner of the file service, never by pawcore.
	bucket := "/api/v1/buckets/" + url.PathEscape(s.cfg.PublicBucket)
	_, err := s.files.Do(ctx, http.MethodGet, bucket, nil, nil)
	if errors.Is(err, constants.ErrNotFound) {
		return validate.Invalid("bucket " + s.cfg.PublicBucket + " does not exist yet: create it once in the file service")
	}
	if err != nil {
		return err
	}
	if _, err = s.files.Do(ctx, http.MethodPut, bucket+"/public-folders", nil, map[string]any{"prefix": publicPrefix}); err != nil {
		return err
	}
	// Makes the folder visible before the first image. Fails harmlessly when it already exists.
	_, _ = s.files.Upload(ctx, s.cfg.PublicBucket, publicPrefix+keepFile, "text/plain", []byte("."))
	s.ready = true
	return nil
}

// Buckets lists the buckets of the project and, on the way, prepares the public folder.
func (s *Service) Buckets(ctx context.Context, p user.Principal) (json.RawMessage, error) {
	if err := acl.Require(ctx, p, permFileManage); err != nil {
		return nil, err
	}
	_ = s.ensurePublic(ctx) // best effort: an image upload reports what is wrong
	return s.files.Do(ctx, http.MethodGet, "/api/v1/buckets", nil, nil)
}

// CreateFolder creates a folder by storing a placeholder object in it.
func (s *Service) CreateFolder(ctx context.Context, p user.Principal, bucket, folder string) error {
	if err := acl.Require(ctx, p, permFileManage); err != nil {
		return err
	}
	folder = strings.Trim(folder, "/")
	if bucket == "" || folder == "" || strings.Contains(folder, "..") || strings.Contains(folder, "\\") {
		return validate.Invalid("bucket and a valid folder name are required")
	}
	if _, err := s.files.Upload(ctx, bucket, folder+"/"+keepFile, "text/plain", []byte(".")); err != nil {
		return err
	}
	s.audit.Record(context.WithoutCancel(ctx), p.UserID, "media.folder", "file", "", map[string]any{"bucket": bucket, "folder": folder})
	return nil
}

// byExtension covers the types content sniffing cannot tell apart (office files are zips).
var byExtension = map[string]string{
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".mov":  "video/quicktime",
}

// fileType is the content type without parameters, which the file service requires.
func fileType(name string, content []byte) string {
	if t := byExtension[strings.ToLower(path.Ext(name))]; t != "" {
		return t
	}
	t, _, _ := strings.Cut(http.DetectContentType(content), ";")
	return t
}

// UploadFile stores any file from the file manager.
func (s *Service) UploadFile(ctx context.Context, p user.Principal, bucket, prefix, name string, content []byte) (string, error) {
	if err := acl.Require(ctx, p, permFileManage); err != nil {
		return "", err
	}
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	prefix = strings.Trim(prefix, "/")
	if bucket == "" || name == "." || name == "/" || name == ".." || strings.Contains(prefix, "..") {
		return "", validate.Invalid("bucket and a valid file name are required")
	}
	key := path.Join(prefix, name)
	if _, err := s.files.Upload(ctx, bucket, key, fileType(name, content), content); err != nil {
		return "", err
	}
	s.audit.Record(context.WithoutCancel(ctx), p.UserID, "media.upload", "file", "", map[string]any{"bucket": bucket, "key": key})
	return key, nil
}

// Forward passes one of the file manager operations listed by the handler to the file service.
func (s *Service) Forward(ctx context.Context, p user.Principal, method, path string, q url.Values, body any) (json.RawMessage, error) {
	if err := acl.Require(ctx, p, permFileManage); err != nil {
		return nil, err
	}
	data, err := s.files.Do(ctx, method, path, q, body)
	if err == nil && method != http.MethodGet {
		s.audit.Record(context.WithoutCancel(ctx), p.UserID, "media."+strings.ToLower(method), "file", "", map[string]any{"path": path, "query": q.Encode()})
	}
	return data, err
}
