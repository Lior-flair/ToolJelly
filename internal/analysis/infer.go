package analysis

import (
	"errors"
	"sort"
	"strings"
)

// InferTemplate only records field paths, never sample values.
func InferTemplate(payload any) (TemplateConfig, error) {
	aliases := map[string][]string{
		"path":        {"path", "routePath", "routerPath", "menuPath", "url", "link", "uri"},
		"routeId":     {"routeId", "menuId", "id", "key"},
		"name":        {"meta.title", "title", "menuName", "label", "name", "routeName"},
		"component":   {"component", "componentPath", "view", "viewPath", "componentName"},
		"children":    {"children", "routes", "childMenus", "subMenus", "childList", "items", "menus"},
		"permissions": {"permissions", "permission", "perms", "permissionCode", "auth", "meta.permissions", "meta.perms", "meta.auth"},
		"enabled":     {"enabled", "visible", "isEnabled", "status"},
		"redirect":    {"redirect", "redirectTo"},
	}
	var config TemplateConfig
	config.Defaults.Enabled = true
	config.PermissionSeparator = ","
	config.Fields = map[string][]string{}
	best := -1
	var chosen []any
	var visit func(any, string, int)
	visit = func(value any, path string, depth int) {
		if depth > 12 {
			return
		}
		switch v := value.(type) {
		case map[string]any:
			keys := make([]string, 0, len(v))
			for k := range v {
				if k != "" && !strings.ContainsAny(k, ".,") {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			for _, key := range keys {
				full := key
				if path != "" {
					full = path + "." + key
				}
				switch strings.ToLower(key) {
				case "roles", "role", "rolecodes", "rolenames", "rolelist":
					if len(normalizeValues(v[key], ",")) > 0 {
						config.RolePaths = append(config.RolePaths, full)
					}
				case "permissions", "permission", "perms", "permissioncodes", "authorities", "permissionlist":
					if len(normalizeValues(v[key], ",")) > 0 {
						config.GlobalPermissionPaths = append(config.GlobalPermissionPaths, full)
					}
				}
				visit(v[key], full, depth+1)
			}
		case []any:
			score := 0
			hits := 0
			for _, raw := range v {
				node, ok := raw.(map[string]any)
				if !ok || stringField(node, aliases["path"]) == "" {
					continue
				}
				hits++
				if stringField(node, aliases["component"]) != "" {
					score += 4
				}
				if arrayField(node, aliases["children"]) != nil {
					score += 2
				}
				if stringField(node, aliases["name"]) != "" {
					score++
				}
			}
			if hits == 0 {
				return
			}
			score = score*10/hits + hits*10/len(v)
			switch strings.ToLower(path[strings.LastIndex(path, ".")+1:]) {
			case "routes", "menus", "routers", "menulist", "routelist", "menutree", "routerlist", "navigation":
				score += 60
			}
			if score > best {
				best = score
				chosen = v
				config.RouteListPath = path
			}
		}
	}
	visit(payload, "", 0)
	if best < 0 {
		return config, errors.New("未找到包含路由地址的非空数组，请检查响应内容或手动新增模板")
	}
	seen := map[string]bool{}
	var inspect func([]any)
	inspect = func(nodes []any) {
		for _, raw := range nodes {
			node, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			for field, keys := range aliases {
				for _, key := range keys {
					val, exists := lookup(node, key)
					if !exists || val == nil {
						continue
					}
					if field == "children" {
						children, ok := val.([]any)
						if !ok {
							continue
						}
						inspect(children)
					}
					seen[key] = true
				}
			}
		}
	}
	inspect(chosen)
	for field, keys := range aliases {
		for _, key := range keys {
			if seen[key] {
				config.Fields[field] = append(config.Fields[field], key)
			}
		}
	}
	if len(config.Fields["children"]) == 0 {
		config.Fields["children"] = []string{"children"}
	}
	return config, nil
}
