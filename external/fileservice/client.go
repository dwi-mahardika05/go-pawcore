// Package fileservice is the HTTP client of the file service (file manager in front of MinIO).
package fileservice

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
)

// Client signs its own short-lived tokens: the file service refuses tokens that live longer than
// its JWT_MAX_TTL, so a fixed token in the configuration cannot work.
type Client struct {
	base, project string
	secret        []byte
	http          *http.Client
}

// New takes the project id and secret as listed in the file service's projects.json.
func New(base, project, secret string) *Client {
	return &Client{base: base, project: project, secret: []byte(secret), http: &http.Client{Timeout: 2 * time.Minute}}
}

const (
	audience = "file-service"
	scopes   = "object:read object:write object:delete bucket:read bucket:admin"
	tokenTTL = 5 * time.Minute
)

// token is an HS256 JWT, the same shape as the file service's auth.Mint.
func (c *Client) token() (string, error) {
	now := time.Now()
	claims, err := json.Marshal(map[string]any{
		"iss": c.project, "aud": audience, "sub": "go-pawcore", "scope": scopes,
		"jti": uuid.NewString(), "iat": now.Unix(), "exp": now.Add(tokenTTL).Unix(),
	})
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signed := enc.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + enc.EncodeToString(claims)
	mac := hmac.New(sha256.New, c.secret)
	mac.Write([]byte(signed))
	return signed + "." + enc.EncodeToString(mac.Sum(nil)), nil
}

// Do calls the file service and returns the "data" of its {code, message, data} envelope.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body any) (json.RawMessage, error) {
	if c.base == "" || c.project == "" || len(c.secret) < 32 {
		return nil, validate.Invalid("file service is not configured (FILE_SERVICE_URL, FILE_SERVICE_PROJECT, FILE_SERVICE_SECRET)")
	}
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	u := c.base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, r)
	if err != nil {
		return nil, err
	}
	token, err := c.token()
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: file service: %v", constants.ErrUnavailable, err)
	}
	defer res.Body.Close()
	var env struct {
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&env)
	switch s := res.StatusCode; {
	case s == http.StatusNoContent:
		return nil, nil
	case s < 300:
		if decodeErr != nil {
			return nil, fmt.Errorf("%w: file service sent an unreadable answer", constants.ErrUnavailable)
		}
		return env.Data, nil
	case s == http.StatusNotFound:
		return nil, constants.ErrNotFound
	case s == http.StatusUnauthorized || s == http.StatusForbidden:
		// Never pass 401 through: the panel would think the administrator's session ended.
		return nil, validate.Invalid("file service refused the request; check FILE_SERVICE_PROJECT, FILE_SERVICE_SECRET and the project's buckets: " + env.Message)
	case s < 500:
		return nil, validate.Invalid("file service: " + env.Message)
	default:
		return nil, fmt.Errorf("%w: file service answered %d", constants.ErrUnavailable, s)
	}
}

// uploadPlan is the answer of "init upload" (core.InitOutput of the file service).
type uploadPlan struct {
	UploadID string `json:"upload_id"`
	Mode     string `json:"mode"` // single | multipart
	Post     struct {
		URL    string            `json:"url"`
		Fields map[string]string `json:"fields"`
	} `json:"post"`
	PartSize int64 `json:"part_size"`
	Parts    []struct {
		Part int    `json:"part"`
		URL  string `json:"url"`
	} `json:"parts"`
}

// Upload runs init, sends the bytes to storage and completes the upload. It returns the public
// URL of the file, which is "" unless the key is inside a public folder.
func (c *Client) Upload(ctx context.Context, bucket, key, contentType string, content []byte) (string, error) {
	data, err := c.Do(ctx, http.MethodPost, "/api/v1/uploads", nil, map[string]any{
		"bucket": bucket, "key": key, "content_type": contentType, "size": len(content),
	})
	if err != nil {
		return "", err
	}
	var plan uploadPlan
	if err := json.Unmarshal(data, &plan); err != nil || plan.UploadID == "" {
		return "", fmt.Errorf("%w: unreadable upload plan", constants.ErrUnavailable)
	}
	path := "/api/v1/uploads/" + url.PathEscape(plan.UploadID)
	var info struct {
		PublicURL string `json:"public_url"`
	}
	if err = c.send(ctx, plan, content); err == nil {
		if data, err = c.Do(ctx, http.MethodPost, path+"/complete", nil, nil); err == nil {
			err = json.Unmarshal(data, &info)
		}
	}
	if err != nil {
		_, _ = c.Do(context.WithoutCancel(ctx), http.MethodDelete, path, nil, nil)
		return "", err
	}
	return info.PublicURL, nil
}

func (c *Client) send(ctx context.Context, p uploadPlan, content []byte) error {
	if p.Mode == "multipart" {
		for _, part := range p.Parts {
			from := min(int64(part.Part-1)*p.PartSize, int64(len(content)))
			to := min(from+p.PartSize, int64(len(content)))
			if err := c.put(ctx, http.MethodPut, part.URL, "", content[from:to]); err != nil {
				return err
			}
		}
		return nil
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range p.Post.Fields {
		if err := w.WriteField(k, v); err != nil {
			return err
		}
	}
	f, err := w.CreateFormFile("file", "upload") // S3 wants the file last
	if err != nil {
		return err
	}
	_, _ = f.Write(content)
	if err := w.Close(); err != nil {
		return err
	}
	return c.put(ctx, http.MethodPost, p.Post.URL, w.FormDataContentType(), body.Bytes())
}

// put sends bytes to a presigned address; the bearer token is deliberately not sent.
func (c *Client) put(ctx context.Context, method, u, contentType string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: storage upload failed", constants.ErrUnavailable)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("%w: storage answered %d", constants.ErrUnavailable, res.StatusCode)
	}
	return nil
}
