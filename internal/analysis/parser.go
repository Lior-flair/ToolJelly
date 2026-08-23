package analysis

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type TemplateConfig struct {
	RouteListPath         string              `json:"routeListPath"`
	GlobalPermissionPaths []string            `json:"globalPermissionPaths"`
	RolePaths             []string            `json:"rolePaths"`
	Fields                map[string][]string `json:"fields"`
	PermissionSeparator   string              `json:"permissionSeparator"`
	Defaults              struct {
		Enabled bool `json:"enabled"`
	} `json:"defaults"`
}

type Route struct {
	ExternalID       string   `json:"externalId"`
	ParentExternalID string   `json:"parentExternalId"`
	Name             string   `json:"name"`
	Path             string   `json:"path"`
	ComponentKey     string   `json:"componentKey"`
	Permissions      []string `json:"permissions"`
	Enabled          bool     `json:"enabled"`
	Redirect         string   `json:"redirect"`
}

type Result struct {
	Routes            []Route  `json:"routes"`
	GlobalPermissions []string `json:"globalPermissions"`
	Roles             []string `json:"roles"`
	Warnings          []string `json:"warnings"`
}

func Parse(config TemplateConfig, payload any) (Result, error) {
	if len(config.Fields["path"]) == 0 || len(config.Fields["children"]) == 0 {
		return Result{}, errors.New("template fields.path and fields.children are required")
	}
	if config.PermissionSeparator == "" {
		config.PermissionSeparator = ","
	}
	listValue, ok := lookup(payload, config.RouteListPath)
	if !ok {
		return Result{}, fmt.Errorf("route list path %q was not found", config.RouteListPath)
	}
	list, ok := listValue.([]any)
	if !ok {
		return Result{}, fmt.Errorf("route list path %q is not an array", config.RouteListPath)
	}
	result := Result{GlobalPermissions: valuesAt(payload, config.GlobalPermissionPaths, config.PermissionSeparator), Roles: valuesAt(payload, config.RolePaths, config.PermissionSeparator)}
	var walk func([]any, string)
	walk = func(nodes []any, parent string) {
		for index, raw := range nodes {
			node, object := raw.(map[string]any)
			if !object {
				result.Warnings = append(result.Warnings, fmt.Sprintf("ignored non-object route node at index %d", index))
				continue
			}
			path := stringField(node, config.Fields["path"])
			if path == "" {
				result.Warnings = append(result.Warnings, fmt.Sprintf("ignored route node %d without path", index))
				continue
			}
			externalID := stringField(node, config.Fields["routeId"])
			if externalID == "" {
				externalID = path
			}
			route := Route{
				ExternalID: externalID, ParentExternalID: parent,
				Name: stringField(node, config.Fields["name"]), Path: path,
				ComponentKey: stringField(node, config.Fields["component"]),
				Permissions:  valuesFromCandidates(node, config.Fields["permissions"], config.PermissionSeparator),
				Enabled:      enabledField(node, config.Fields["enabled"], config.Defaults.Enabled),
				Redirect:     stringField(node, config.Fields["redirect"]),
			}
			result.Routes = append(result.Routes, route)
			if children := arrayField(node, config.Fields["children"]); children != nil {
				walk(children, externalID)
			}
		}
	}
	walk(list, "")
	if len(result.Routes) == 0 {
		return Result{}, errors.New("no routes with a path could be parsed; create or adjust a template")
	}
	result.GlobalPermissions = uniqueSorted(result.GlobalPermissions)
	result.Roles = uniqueSorted(result.Roles)
	return result, nil
}

func DecodeConfig(raw string) (TemplateConfig, error) {
	var config TemplateConfig
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		return config, fmt.Errorf("invalid template config: %w", err)
	}
	return config, nil
}

func lookup(value any, path string) (any, bool) {
	if strings.TrimSpace(path) == "" {
		return value, true
	}
	current := value
	for _, segment := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[segment]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func stringField(node map[string]any, candidates []string) string {
	for _, candidate := range candidates {
		if value, ok := lookup(node, candidate); ok {
			switch typed := value.(type) {
			case string:
				if strings.TrimSpace(typed) != "" {
					return strings.TrimSpace(typed)
				}
			case json.Number:
				return typed.String()
			case float64:
				return strconv.FormatFloat(typed, 'f', -1, 64)
			}
		}
	}
	return ""
}

func arrayField(node map[string]any, candidates []string) []any {
	for _, candidate := range candidates {
		if value, ok := lookup(node, candidate); ok {
			if list, listOK := value.([]any); listOK {
				return list
			}
		}
	}
	return nil
}

func enabledField(node map[string]any, candidates []string, fallback bool) bool {
	for _, candidate := range candidates {
		value, ok := lookup(node, candidate)
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case bool:
			return typed
		case float64:
			return typed != 0
		case string:
			lower := strings.ToLower(strings.TrimSpace(typed))
			if lower == "false" || lower == "0" || lower == "disabled" || lower == "hidden" {
				return false
			}
			if lower == "true" || lower == "1" || lower == "enabled" || lower == "normal" {
				return true
			}
		}
	}
	return fallback
}

func valuesAt(payload any, paths []string, separator string) []string {
	var values []string
	for _, path := range paths {
		if value, ok := lookup(payload, path); ok {
			values = append(values, normalizeValues(value, separator)...)
		}
	}
	return values
}

func valuesFromCandidates(node map[string]any, candidates []string, separator string) []string {
	for _, path := range candidates {
		if value, ok := lookup(node, path); ok {
			if values := normalizeValues(value, separator); len(values) > 0 {
				return uniqueSorted(values)
			}
		}
	}
	return nil
}

func normalizeValues(value any, separator string) []string {
	var result []string
	switch typed := value.(type) {
	case string:
		for _, item := range strings.Split(typed, separator) {
			if item = strings.TrimSpace(item); item != "" {
				result = append(result, item)
			}
		}
	case []any:
		for _, item := range typed {
			result = append(result, normalizeValues(item, separator)...)
		}
	}
	return result
}

func uniqueSorted(values []string) []string {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value != "" {
			set[value] = struct{}{}
		}
	}
	result := make([]string, 0, len(set))
	for value := range set {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
