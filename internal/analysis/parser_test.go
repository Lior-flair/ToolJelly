package analysis

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseNestedLoginResponse(t *testing.T) {
	var payload any
	raw := `{"data":{"user":{"roles":["admin"]},"permissions":["user:add"],"menus":[{"id":1,"path":"/users","component":"system/user/index","meta":{"title":"用户管理","permission":"user:list"},"children":[{"id":2,"path":"/users/detail","component":"system/user/detail"}]}]}}`
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		t.Fatal(err)
	}
	config := TemplateConfig{RouteListPath: "data.menus", GlobalPermissionPaths: []string{"data.permissions"}, RolePaths: []string{"data.user.roles"}, PermissionSeparator: ",", Fields: map[string][]string{
		"routeId": {"id"}, "name": {"meta.title"}, "path": {"path"}, "component": {"component"}, "permissions": {"meta.permission"}, "children": {"children"},
	}}
	config.Defaults.Enabled = true
	result, err := Parse(config, payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Routes) != 2 || result.Routes[1].ParentExternalID != "1" {
		t.Fatalf("unexpected routes: %#v", result.Routes)
	}
	if len(result.GlobalPermissions) != 1 || result.GlobalPermissions[0] != "user:add" {
		t.Fatalf("unexpected permissions: %#v", result.GlobalPermissions)
	}
	if len(result.Roles) != 1 || result.Roles[0] != "admin" {
		t.Fatalf("unexpected roles: %#v", result.Roles)
	}
}

func TestParseReportsMissingTemplate(t *testing.T) {
	config := TemplateConfig{RouteListPath: "data.menus", Fields: map[string][]string{"path": {"path"}, "children": {"children"}}}
	_, err := Parse(config, map[string]any{"data": map[string]any{}})
	if err == nil {
		t.Fatal("expected missing route list error")
	}
}
