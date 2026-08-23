package api

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type stagedArtifact struct {
	RelativePath string
	LocalPath    string
	Size         int64
}

type uploadSession struct {
	ID        string
	ServerID  uint
	Directory string
	CreatedAt time.Time
	Files     []stagedArtifact
}

func (a *API) startUpload(c *gin.Context) {
	serverID, ok := idParam(c)
	if !ok {
		return
	}
	random := make([]byte, 20)
	if _, err := rand.Read(random); err != nil {
		fail(c, http.StatusInternalServerError, "could not create upload session")
		return
	}
	id := hex.EncodeToString(random)
	directory, err := os.MkdirTemp("", "zero-devops-upload-"+id+"-")
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create local upload workspace")
		return
	}
	session := &uploadSession{ID: id, ServerID: serverID, Directory: directory, CreatedAt: time.Now()}
	a.uploadMu.Lock()
	a.removeExpiredUploadsLocked()
	a.uploads[id] = session
	a.uploadMu.Unlock()
	c.JSON(http.StatusCreated, gin.H{"uploadId": id})
}

func (a *API) uploadFile(c *gin.Context) {
	serverID, ok := idParam(c)
	if !ok {
		return
	}
	uploadID := c.Param("uploadId")
	relative, err := safeRelativeArtifactPath(c.PostForm("path"))
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	a.uploadMu.Lock()
	session := a.uploads[uploadID]
	a.uploadMu.Unlock()
	if session == nil || session.ServerID != serverID || time.Since(session.CreatedAt) > time.Hour {
		fail(c, http.StatusNotFound, "upload session not found or expired")
		return
	}
	header, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "file is required")
		return
	}
	source, err := header.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "could not read uploaded file")
		return
	}
	defer source.Close()
	target := filepath.Join(session.Directory, filepath.FromSlash(relative))
	relativeCheck, relErr := filepath.Rel(session.Directory, target)
	if relErr != nil || relativeCheck == ".." || strings.HasPrefix(relativeCheck, ".."+string(os.PathSeparator)) {
		fail(c, http.StatusBadRequest, "unsafe upload path")
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		fail(c, http.StatusInternalServerError, "could not create staged folder")
		return
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not stage uploaded file")
		return
	}
	written, copyErr := io.Copy(file, source)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		fail(c, http.StatusInternalServerError, "could not finish staging uploaded file")
		return
	}
	a.uploadMu.Lock()
	if current := a.uploads[uploadID]; current != nil {
		current.Files = append(current.Files, stagedArtifact{RelativePath: relative, LocalPath: target, Size: written})
	}
	a.uploadMu.Unlock()
	c.JSON(http.StatusCreated, gin.H{"path": relative, "size": written})
}

func (a *API) cancelUpload(c *gin.Context) {
	serverID, ok := idParam(c)
	if !ok {
		return
	}
	uploadID := c.Param("uploadId")
	a.uploadMu.Lock()
	session := a.uploads[uploadID]
	if session != nil && session.ServerID == serverID {
		delete(a.uploads, uploadID)
	} else {
		session = nil
	}
	a.uploadMu.Unlock()
	if session == nil {
		fail(c, http.StatusNotFound, "upload session not found")
		return
	}
	cleanupUploadDirectory(session.Directory)
	c.JSON(http.StatusOK, gin.H{"cancelled": true})
}

func (a *API) takeUpload(serverID uint, uploadID string) (*uploadSession, error) {
	a.uploadMu.Lock()
	defer a.uploadMu.Unlock()
	session := a.uploads[uploadID]
	if session == nil || session.ServerID != serverID || time.Since(session.CreatedAt) > time.Hour {
		return nil, fmt.Errorf("upload session not found or expired")
	}
	delete(a.uploads, uploadID)
	return session, nil
}

func (a *API) removeExpiredUploadsLocked() {
	for id, session := range a.uploads {
		if time.Since(session.CreatedAt) > time.Hour {
			cleanupUploadDirectory(session.Directory)
			delete(a.uploads, id)
		}
	}
}

func cleanupUploadDirectory(directory string) {
	for attempt := 0; attempt < 6; attempt++ {
		if err := os.RemoveAll(directory); err == nil {
			if _, statErr := os.Stat(directory); os.IsNotExist(statErr) {
				return
			}
		}
		time.Sleep(time.Duration(attempt+1) * 150 * time.Millisecond)
	}
}
