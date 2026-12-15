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

func TestInferRouteTemplate(t *testing.T) {
	for _, tc := range []struct {
		raw, path string
		count     int
	}{
		{`{"data":{"files":[{"url":"img"}],"menus":[{"menuId":1,"path":"/a","meta":{"title":"A"},"children":[{"url":"/b","component":"B","perms":"b:view"}]}],"user":{"roles":["admin"]},"permissions":["read"]}}`, "data.menus", 2},
		{`[{"routePath":"/users"}]`, "", 1},
		{`{"data":{"menus":[]}}`, "", 0},
	} {
		var payload any
		if err := json.Unmarshal([]byte(tc.raw), &payload); err != nil {
			t.Fatal(err)
		}
		config, err := InferTemplate(payload)
		if tc.count == 0 {
			if err == nil {
				t.Fatal("accepted empty menu")
			}
			continue
		}
		if err != nil || config.RouteListPath != tc.path {
			t.Fatal(config, err)
		}
		result, err := Parse(config, payload)
		if err != nil || len(result.Routes) != tc.count {
			t.Fatal(result, err)
		}
		if tc.count == 2 && (result.Routes[0].Name != "A" || result.Routes[1].ComponentKey != "B" || result.Routes[1].Permissions[0] != "b:view" || result.Roles[0] != "admin" || result.GlobalPermissions[0] != "read") {
			t.Fatal(result)
		}
	}
}
