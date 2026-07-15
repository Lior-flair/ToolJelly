package api

import (
	"errors"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"

	"github.com/gin-gonic/gin"
)

type openURLInput struct {
	URL string `json:"url" binding:"required"`
}

func validateExternalURL(value string) (string, error) {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(value))
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("invalid website URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("only HTTP and HTTPS website URLs can be opened")
	}
	return parsed.String(), nil
}

func launchExternalURL(value string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", value)
	case "darwin":
		command = exec.Command("open", value)
	default:
		command = exec.Command("xdg-open", value)
	}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}

func (a *API) openExternalURL(c *gin.Context) {
	var input openURLInput
	if err := c.ShouldBindJSON(&input); err != nil {
		fail(c, http.StatusBadRequest, "website URL is required")
		return
	}
	websiteURL, err := validateExternalURL(input.URL)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := launchExternalURL(websiteURL); err != nil {
		fail(c, http.StatusInternalServerError, "could not open the system browser")
		return
	}
	c.Status(http.StatusNoContent)
}
