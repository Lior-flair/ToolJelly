package nginx

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

type ServerBlock struct {
	HostPort       int             `json:"hostPort"`
	Container      string          `json:"container,omitempty"`
	ReadOnly       bool            `json:"readOnly,omitempty"`
	File           string          `json:"file"`
	Index          int             `json:"index"`
	ListenPort     int             `json:"listenPort"`
	RootPath       string          `json:"rootPath"`
	HasProxy       bool            `json:"hasProxy"`
	ProxyLocation  string          `json:"proxyLocation,omitempty"`
	ProxyPass      string          `json:"proxyPass,omitempty"`
	ProxyLocations []ProxyLocation `json:"proxyLocations,omitempty"`
	Raw            string          `json:"raw"`
	HTMLProject    bool            `json:"htmlProject"`
	ProjectTitle   string          `json:"projectTitle,omitempty"`
	TitlePath      string          `json:"titlePath,omitempty"`
}

type ProxyLocation struct {
	Location  string `json:"location"`
	ProxyPass string `json:"proxyPass"`
	Raw       string `json:"raw"`
}

var (
	serverStart = regexp.MustCompile(`(?m)\bserver\s*\{`)
	listenRE    = regexp.MustCompile(`(?m)^\s*listen\s+([^;]+);`)
	rootRE      = regexp.MustCompile(`(?m)^\s*root\s+([^;]+);`)
	proxyRE     = regexp.MustCompile(`\bproxy_pass\s+`)
	locationRE  = regexp.MustCompile(`(?m)^\s*location\s+([^{};]+)\s*\{`)
	proxyPassRE = regexp.MustCompile(`(?m)^\s*proxy_pass\s+([^;]+);`)
	portAtEndRE = regexp.MustCompile(`:(\d+)$`)
	digitsRE    = regexp.MustCompile(`^\d+$`)
	dumpHeader  = regexp.MustCompile(`(?m)^# configuration file (.+):\r?$`)
	tryFilesRE  = regexp.MustCompile(`(?m)^\s*try_files\s+([^;]+);`)
)

type ConfigFile struct {
	ReadOnly bool   `json:"readOnly,omitempty"`
	Path     string `json:"path"`
	Content  string `json:"content"`
}

// ParseDump splits nginx -T output into the source files reported by Nginx.
// nginx -T resolves the active include graph itself, including glob patterns
// and configuration files located outside /etc/nginx.
func ParseDump(output string) []ConfigFile {
	matches := dumpHeader.FindAllStringSubmatchIndex(output, -1)
	files := make([]ConfigFile, 0, len(matches))
	for i, match := range matches {
		contentStart := match[1]
		contentEnd := len(output)
		if i+1 < len(matches) {
			contentEnd = matches[i+1][0]
		}
		filePath := strings.TrimSpace(output[match[2]:match[3]])
		content := strings.TrimSpace(output[contentStart:contentEnd])
		files = append(files, ConfigFile{Path: filePath, Content: content})
	}
	return files
}

func Parse(file, source string) []ServerBlock {
	clean := stripComments(source)
	var blocks []ServerBlock
	offset := 0
	for {
		loc := serverStart.FindStringIndex(clean[offset:])
		if loc == nil {
			break
		}
		start := offset + loc[0]
		open := offset + loc[1] - 1
		end := matchingBrace(clean, open)
		if end < 0 {
			break
		}
		raw := source[start:min(end+1, len(source))]
		port := parseListenPort(raw)
		root := ""
		if match := rootRE.FindStringSubmatch(raw); len(match) > 1 {
			root = strings.TrimSpace(match[1])
		}
		proxyLocations := ParseProxyLocations(raw)
		proxyLocation, proxyPass := "", ""
		if len(proxyLocations) > 0 {
			proxyLocation, proxyPass = proxyLocations[0].Location, proxyLocations[0].ProxyPass
		}
		blocks = append(blocks, ServerBlock{
			File: file, Index: len(blocks), ListenPort: port, RootPath: root,
			HasProxy: proxyRE.MatchString(raw), ProxyLocation: proxyLocation, ProxyPass: proxyPass,
			ProxyLocations: proxyLocations, Raw: raw,
		})
		offset = end + 1
	}
	return blocks
}

func ParseProxyLocations(source string) []ProxyLocation {
	locations := make([]ProxyLocation, 0)
	for _, match := range locationRE.FindAllStringSubmatchIndex(source, -1) {
		if len(match) < 4 {
			continue
		}
		open := match[1] - 1
		end := matchingBrace(source, open)
		if end < 0 {
			continue
		}
		proxy := proxyPassRE.FindStringSubmatch(source[open+1 : end])
		if len(proxy) < 2 {
			continue
		}
		fields := strings.Fields(strings.TrimSpace(source[match[2]:match[3]]))
		if len(fields) == 0 {
			continue
		}
		locations = append(locations, ProxyLocation{
			Location: fields[len(fields)-1], ProxyPass: strings.TrimSpace(proxy[1]),
			Raw: source[match[0] : end+1],
		})
	}
	return locations
}

// HTMLCandidates returns possible HTML entry files for a server block.
// try_files fallbacks are URIs, so /app/index.html resolves below root.
func HTMLCandidates(block ServerBlock) []string {
	if !strings.HasPrefix(block.RootPath, "/") {
		return nil
	}
	candidates := []string{path.Join(block.RootPath, "index.html")}
	seen := map[string]bool{candidates[0]: true}
	for _, match := range tryFilesRE.FindAllStringSubmatch(block.Raw, -1) {
		if len(match) < 2 {
			continue
		}
		for _, value := range strings.Fields(match[1]) {
			if strings.HasPrefix(value, "=") || strings.HasPrefix(value, "@") ||
				strings.Contains(value, "$") || !strings.HasSuffix(strings.ToLower(value), ".html") {
				continue
			}
			candidate := path.Join(block.RootPath, strings.TrimPrefix(value, "/"))
			if !seen[candidate] {
				candidates = append(candidates, candidate)
				seen[candidate] = true
			}
		}
	}
	return candidates
}

func parseListenPort(source string) int {
	match := listenRE.FindStringSubmatch(source)
	if len(match) < 2 {
		return 80
	}
	endpoint := strings.Fields(strings.TrimSpace(match[1]))
	if len(endpoint) == 0 || strings.HasPrefix(endpoint[0], "unix:") {
		return 0
	}
	value := endpoint[0]
	if digitsRE.MatchString(value) {
		port, _ := strconv.Atoi(value)
		return port
	}
	if portMatch := portAtEndRE.FindStringSubmatch(value); len(portMatch) > 1 {
		port, _ := strconv.Atoi(portMatch[1])
		return port
	}
	return 80
}

func matchingBrace(source string, open int) int {
	depth := 0
	var quote rune
	escaped := false
	for i, r := range source[open:] {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
		} else if r == '{' {
			depth++
		} else if r == '}' {
			depth--
			if depth == 0 {
				return open + i
			}
		}
	}
	return -1
}

func stripComments(source string) string {
	lines := strings.Split(source, "\n")
	for i, line := range lines {
		if at := strings.Index(line, "#"); at >= 0 {
			lines[i] = line[:at] + strings.Repeat(" ", len(line)-at)
		}
	}
	return strings.Join(lines, "\n")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
