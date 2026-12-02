// Media service: validated uploads to S3-compatible object storage
// (SeaweedFS locally; AWS S3, Cloudflare R2, MinIO etc. in production)
// for product images, KYC documents, issue photos and avatars. Public images
// are served directly; KYC documents and issue photos are only served to the
// uploader and admins.
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/app"
	"github.com/binisog/binstore/backend/pkg/auth"
	"github.com/binisog/binstore/backend/pkg/config"
	"github.com/binisog/binstore/backend/pkg/httpx"
	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type svc struct {
	*app.App
	s3     *minio.Client
	bucket string
}

var allowed = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "application/pdf": ".pdf",
}

// kinds and whether their files are publicly readable.
var kinds = map[string]bool{"product": true, "category": true, "avatar": true, "kyc": false, "issue": false}

func main() {
	a := app.New("media-service", app.Options{})
	cli, err := minio.New(config.Get("S3_ENDPOINT", "objectstore:8333"), &minio.Options{
		Creds:  credentials.NewStaticV4(config.Get("S3_ACCESS_KEY", "binstore"), config.Get("S3_SECRET_KEY", "binstore-secret"), ""),
		Secure: config.Bool("S3_USE_SSL", false),
	})
	app.Must(err, "s3 client")
	s := &svc{App: a, s3: cli, bucket: config.Get("S3_BUCKET", "binstore-media")}
	app.Must(s.ensureBucket(a.Ctx), "s3 bucket")

	mux := http.NewServeMux()
	mux.HandleFunc("POST /media/upload", auth.Require(s.upload))
	mux.HandleFunc("GET /media/files/{key...}", httpx.H(s.serve))
	a.Serve(mux)
}

func (s *svc) ensureBucket(ctx context.Context) error {
	var err error
	for i := 0; i < 30; i++ {
		var ok bool
		if ok, err = s.s3.BucketExists(ctx, s.bucket); err == nil {
			if ok {
				return nil
			}
			return s.s3.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{})
		}
		time.Sleep(2 * time.Second)
	}
	return err
}

func (s *svc) upload(w http.ResponseWriter, r *http.Request) error {
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		return httpx.BadRequest("File too large (max 10 MB)")
	}
	kind := r.FormValue("kind")
	if _, ok := kinds[kind]; !ok {
		return httpx.Validation(map[string]string{"kind": "must be product, category, avatar, kyc or issue"})
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		return httpx.BadRequest("Upload a file in the 'file' field")
	}
	defer f.Close()
	// Sniff the real content type instead of trusting the client.
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	ctype := http.DetectContentType(head[:n])
	ext, ok := allowed[ctype]
	if !ok {
		return httpx.Validation(map[string]string{"file": "Only JPEG, PNG, WEBP images or PDF documents are allowed"})
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	p := auth.MustUser(r)
	key := fmt.Sprintf("%s/%s/%s%s", kind, time.Now().Format("2006/01"), uuid.NewString(), ext)
	_, err = s.s3.PutObject(r.Context(), s.bucket, key, f, hdr.Size, minio.PutObjectOptions{
		ContentType:  ctype,
		UserMetadata: map[string]string{"owner": p.UserID, "original-name": path.Base(hdr.Filename)},
	})
	if err != nil {
		return err
	}
	return httpx.Created(w, map[string]any{"key": key, "url": s.Cfg.PublicBaseURL + "/api/v1/media/files/" + key, "content_type": ctype, "size": hdr.Size})
}

func (s *svc) serve(w http.ResponseWriter, r *http.Request) error {
	key := r.PathValue("key")
	if strings.Contains(key, "..") {
		return httpx.NotFound("File not found")
	}
	kind := strings.SplitN(key, "/", 2)[0]
	public, known := kinds[kind]
	if !known {
		return httpx.NotFound("File not found")
	}
	obj, err := s.s3.GetObject(r.Context(), s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return httpx.NotFound("File not found")
	}
	defer obj.Close()
	info, err := obj.Stat()
	if err != nil {
		return httpx.NotFound("File not found")
	}
	if !public {
		// Private documents: owner or admin only. Browsers may pass the token as ?token=.
		tok := auth.BearerToken(r)
		if tok == "" {
			tok = r.URL.Query().Get("token")
		}
		c, err := auth.Parse(s.Cfg.JWTSecret, tok)
		if err != nil || (c.Role != auth.RoleAdmin && c.Subject != owner(info.UserMetadata)) {
			return httpx.Forbidden("You cannot view this document")
		}
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	w.Header().Set("Content-Type", info.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, path.Base(key), info.LastModified, obj)
	return nil
}

func owner(meta map[string]string) string {
	for k, v := range meta {
		if strings.EqualFold(k, "owner") || strings.EqualFold(k, "x-amz-meta-owner") {
			return v
		}
	}
	return ""
}
