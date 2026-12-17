package main

import (
	"archive/zip"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// writeSessionZip writes dsh-session-<id>.zip beside the session log.
// The archive holds session.jsonl plus each attachment the log names:
// images under media/<digest>.<ext>, other files under files/<prefix>/<digest>/<name>.
func writeSessionZip(ses *Session, workspace string) (string, error) {
	log, err := os.ReadFile(filepath.Join(ses.dir, "events.jsonl"))
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if len(log) > 0 && log[len(log)-1] != '\n' {
		log = append(log, '\n')
	}
	path := filepath.Join(ses.dir, "dsh-session-"+ses.Meta.ID+".zip")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	zw := zip.NewWriter(f)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, 6)
	})
	if err := writeZipBytes(zw, "session.jsonl", log); err != nil {
		_ = zw.Close()
		_ = f.Close()
		return "", err
	}
	seen := map[string]bool{}
	for _, ev := range ses.Events() {
		for _, name := range attachmentNames(ev.Data["attachments"]) {
			full := name
			if !filepath.IsAbs(full) {
				full = filepath.Join(workspace, name)
			}
			body, err := os.ReadFile(full)
			if err != nil {
				continue
			}
			sum := sha256.Sum256(body)
			digest := hex.EncodeToString(sum[:])
			entry := fileZipPath(digest, filepath.Base(name))
			if ext := imageExt(name); ext != "" {
				entry = "media/" + digest + ext
			}
			if seen[entry] {
				continue
			}
			seen[entry] = true
			if err := writeZipBytes(zw, entry, body); err != nil {
				_ = zw.Close()
				_ = f.Close()
				return "", err
			}
		}
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return path, nil
}

func writeZipBytes(zw *zip.Writer, name string, body []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

func attachmentNames(v any) []string {
	switch names := v.(type) {
	case []string:
		return names
	case []any:
		var out []string
		for _, item := range names {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func fileZipPath(digest, name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '\\' || r == '/' || r < 0x20 || r == 0x7f {
			return '_'
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		name = "file"
	}
	return "files/" + digest[:2] + "/" + digest + "/" + name
}

func imageExt(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return ".png"
	case ".jpg", ".jpeg":
		return ".jpg"
	case ".gif":
		return ".gif"
	case ".webp":
		return ".webp"
	default:
		return ""
	}
}
