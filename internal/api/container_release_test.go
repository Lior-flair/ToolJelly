package api

import (
	"strings"
	"testing"

	"zero-devops-shell/internal/model"
)

func TestContainerReleaseValidation(t *testing.T) {
	docker := model.Release{Runtime: "docker", Root: "team-api", Image: "registry.example.com:5000/app/api:v2", HealthSeconds: 15}
	compose := docker
	compose.Runtime = "compose"
	compose.ComposeFile = "/srv/team/compose.yaml"
	compose.ComposeProject = "team"
	compose.HealthURL = "http://127.0.0.1:8080/health"
	for _, r := range []model.Release{docker, compose} {
		if !validContainerRelease(r) {
			t.Fatalf("rejected %s", r.Runtime)
		}
		r.Image = "sha256:" + strings.Repeat("a", 64)
		if !validContainerRelease(r) {
			t.Fatal("rejected immutable rollback")
		}
	}
	for _, mutate := range []func(*model.Release){
		func(r *model.Release) { r.Runtime = "unknown" },
		func(r *model.Release) { r.Runtime = "docker" },
		func(r *model.Release) { r.Root = "--all" },
		func(r *model.Release) { r.Root = "app; id" },
		func(r *model.Release) { r.Image = "--help" },
		func(r *model.Release) { r.Image = "user:password@registry/app" },
		func(r *model.Release) { r.ComposeProject = "-p" },
		func(r *model.Release) { r.ComposeFile = "compose.yaml" },
		func(r *model.Release) { r.ComposeFile = "/srv/../compose.yaml" },
		func(r *model.Release) { r.HealthURL = "http://example.org/" },
		func(r *model.Release) { r.HealthSeconds = 121 },
	} {
		r := compose
		mutate(&r)
		if validContainerRelease(r) {
			t.Errorf("accepted invalid release %+v", r)
		}
	}
}
