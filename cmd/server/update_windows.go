package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	gover "go/version"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"
)

const repo = "Lior-flair/Zero-DevOps-Shell"
const apiURL = "https://api.github.com/repos/" + repo + "/releases/"

var stable = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type asset struct {
	ID, Size     int64
	Name, Digest string
}
type release struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []asset
}

func (r release) newer(current string) bool {
	return !r.Draft && !r.Prerelease && stable.MatchString(r.Tag) && stable.MatchString(current) && gover.Compare("go"+r.Tag[1:], "go"+current[1:]) > 0
}

func github(ctx context.Context, path, accept string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	client := http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 || req.URL.Scheme != "https" {
			return fmt.Errorf("invalid redirect")
		}

		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub request failed")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("GitHub HTTP %d", res.StatusCode)
	}
	return res.Body, nil
}

func verifiedCopy(w io.Writer, body io.Reader, a asset) error {
	if a.Size <= 0 || a.Size > 256<<20 {
		return fmt.Errorf("invalid size")
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(body, a.Size+1))
	if err != nil {
		return err
	}
	if n != a.Size || fmt.Sprintf("sha256:%x", h.Sum(nil)) != a.Digest {
		return fmt.Errorf("release size or SHA-256 mismatch")
	}
	return nil
}

func checkUpdate() bool {
	if !stable.MatchString(version) || os.Getenv("ZDS_DISABLE_UPDATE") == "1" || os.Getenv("ZDS_UI_URL") != "" {
		return false
	}
	ok, err := upgrade()
	if err != nil {
		log.Printf("update skipped: %v", err)
	}
	return ok
}

func upgrade() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	body, err := github(ctx, "latest", "application/vnd.github+json")
	if err != nil {
		return false, err
	}
	var r release
	err = json.NewDecoder(io.LimitReader(body, 2<<20)).Decode(&r)
	body.Close()
	if err != nil || !r.newer(version) {
		return false, err
	}
	for _, a := range r.Assets {
		if a.Name != "zero-devops-shell.exe" || a.ID <= 0 || len(a.Digest) != 71 {
			continue
		}
		log.Printf("downloading %s", r.Tag)
		dl, stop := context.WithTimeout(context.Background(), 3*time.Minute)
		defer stop()
		src, err := github(dl, fmt.Sprintf("assets/%d", a.ID), "application/octet-stream")
		if err != nil {
			return false, err
		}
		defer src.Close()
		exe, err := os.Executable()
		if err != nil {
			return false, err
		}
		f, err := os.CreateTemp(filepath.Dir(exe), ".zds-*.tmp")
		if err != nil {
			return false, err
		}
		defer os.Remove(f.Name())
		err = verifiedCopy(f, src, a)
		closeErr := f.Close()
		if err != nil {
			return false, err
		}
		if closeErr != nil {
			return false, closeErr
		}
		return replaceAndStart(exe, f.Name())
	}
	return false, fmt.Errorf("missing Windows release asset or digest")
}

func replaceAndStart(exe, next string) (bool, error) {
	backup := next + ".old"
	if err := os.Rename(exe, backup); err != nil {
		return false, err
	}
	err := os.Rename(next, exe)
	if err == nil {
		cmd := exec.Command(exe, os.Args[1:]...)
		err = cmd.Start()
		if err == nil {
			// Windows may keep the previous image locked until this process exits.
			if e := os.Remove(backup); e != nil {
				log.Printf("previous version retained at %s", backup)
			}
			return true, nil
		}
	}
	if e := os.Rename(backup, exe); e != nil {
		return false, fmt.Errorf("%v; restore %s manually: %w", err, backup, e)
	}
	return false, err
}
