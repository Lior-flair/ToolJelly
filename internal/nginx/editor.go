package nginx

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var proxyDirectiveRE = regexp.MustCompile(`(?m)^(\s*proxy_pass\s+)[^;]+;`)

// ReplaceServerBlock replaces one server block by the same zero-based index used by Parse.
func ReplaceServerBlock(source string, index int, replacement string) (string, error) {
	if index < 0 {
		return "", errors.New("invalid server block index")
	}
	clean := stripComments(source)
	offset := 0
	found := 0
	for {
		location := serverStart.FindStringIndex(clean[offset:])
		if location == nil {
			break
		}
		start := offset + location[0]
		open := offset + location[1] - 1
		end := matchingBrace(clean, open)
		if end < 0 {
			return "", errors.New("server block has unmatched braces")
		}
		if found == index {
			return source[:start] + replacement + source[end+1:], nil
		}
		found++
		offset = end + 1
	}
	return "", errors.New("server block no longer exists")
}

// UpsertProxyLocation adds a proxy location or updates the selected existing one.
func UpsertProxyLocation(serverBlock, oldLocation, newLocation, upstream string) (string, error) {
	oldLocation = strings.TrimSpace(oldLocation)
	newLocation = strings.TrimSpace(newLocation)
	upstream = strings.TrimSpace(upstream)
	if newLocation == "" || upstream == "" {
		return "", errors.New("location and proxy target are required")
	}

	matches := locationRE.FindAllStringSubmatchIndex(serverBlock, -1)
	selected := -1
	for index, match := range matches {
		fields := strings.Fields(strings.TrimSpace(serverBlock[match[2]:match[3]]))
		if len(fields) == 0 {
			continue
		}
		location := fields[len(fields)-1]
		if location == newLocation && oldLocation != "" && location != oldLocation {
			return "", fmt.Errorf("location %s already exists", newLocation)
		}
		if (oldLocation != "" && location == oldLocation) || (oldLocation == "" && location == newLocation) {
			selected = index
		}
	}

	if selected >= 0 {
		match := matches[selected]
		open := match[1] - 1
		end := matchingBrace(serverBlock, open)
		if end < 0 {
			return "", errors.New("location block has unmatched braces")
		}
		block := serverBlock[match[0] : end+1]
		pathStart, pathEnd := match[2]-match[0], match[3]-match[0]
		fields := strings.Fields(strings.TrimSpace(block[pathStart:pathEnd]))
		fields[len(fields)-1] = newLocation
		block = block[:pathStart] + strings.Join(fields, " ") + block[pathEnd:]
		if proxyDirectiveRE.MatchString(block) {
			block = proxyDirectiveRE.ReplaceAllString(block, "${1}"+upstream+";")
		} else {
			closing := strings.LastIndex(block, "}")
			indent := leadingIndent(block) + "  "
			block = block[:closing] + indent + "proxy_pass " + upstream + ";\n" + block[closing:]
		}
		return serverBlock[:match[0]] + block + serverBlock[end+1:], nil
	}

	closing := strings.LastIndex(serverBlock, "}")
	if closing < 0 {
		return "", errors.New("server block has no closing brace")
	}
	indent := directiveIndent(serverBlock)
	addition := "\n" + indent + "location " + newLocation + " {\n" + indent + "  proxy_pass " + upstream + ";\n" + indent + "}\n"
	return serverBlock[:closing] + addition + serverBlock[closing:], nil
}

// UpsertProxyLocationContent saves a complete location block while normalizing
// its location path and proxy_pass from the dedicated form fields.
func UpsertProxyLocationContent(serverBlock, oldLocation, newLocation, upstream, content string) (string, error) {
	normalized, err := NormalizeProxyLocationContent(content, newLocation, upstream)
	if err != nil {
		return "", err
	}
	oldLocation = strings.TrimSpace(oldLocation)
	matches := locationRE.FindAllStringSubmatchIndex(serverBlock, -1)
	selected := -1
	for index, match := range matches {
		fields := strings.Fields(strings.TrimSpace(serverBlock[match[2]:match[3]]))
		if len(fields) == 0 {
			continue
		}
		location := fields[len(fields)-1]
		if location == newLocation && oldLocation != "" && location != oldLocation {
			return "", fmt.Errorf("location %s already exists", newLocation)
		}
		if (oldLocation != "" && location == oldLocation) || (oldLocation == "" && location == newLocation) {
			selected = index
		}
	}
	if selected >= 0 {
		match := matches[selected]
		end := matchingBrace(serverBlock, match[1]-1)
		if end < 0 {
			return "", errors.New("location block has unmatched braces")
		}
		replacement := indentBlock(normalized, leadingIndent(serverBlock[match[0]:end+1]))
		return serverBlock[:match[0]] + replacement + serverBlock[end+1:], nil
	}
	closing := strings.LastIndex(serverBlock, "}")
	if closing < 0 {
		return "", errors.New("server block has no closing brace")
	}
	replacement := indentBlock(normalized, directiveIndent(serverBlock))
	return serverBlock[:closing] + "\n" + replacement + "\n" + serverBlock[closing:], nil
}

func NormalizeProxyLocationContent(content, location, upstream string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		content = "location " + location + " {\n  proxy_pass " + upstream + ";\n}"
	}
	matches := locationRE.FindAllStringSubmatchIndex(content, -1)
	if len(matches) != 1 {
		return "", errors.New("complete proxy configuration must contain exactly one location block")
	}
	match := matches[0]
	end := matchingBrace(content, match[1]-1)
	if end < 0 || strings.TrimSpace(content[:match[0]]) != "" || strings.TrimSpace(content[end+1:]) != "" {
		return "", errors.New("complete proxy configuration must be one valid location block")
	}
	block := content[match[0] : end+1]
	pathStart, pathEnd := match[2]-match[0], match[3]-match[0]
	fields := strings.Fields(strings.TrimSpace(block[pathStart:pathEnd]))
	if len(fields) == 0 {
		return "", errors.New("location path is missing")
	}
	fields[len(fields)-1] = location
	block = block[:pathStart] + strings.Join(fields, " ") + block[pathEnd:]
	if index := proxyDirectiveRE.FindStringSubmatchIndex(block); index != nil {
		block = block[:index[2]] + block[index[2]:index[3]] + upstream + ";" + block[index[1]:]
	} else {
		closing := strings.LastIndex(block, "}")
		block = block[:closing] + leadingIndent(block) + "  proxy_pass " + upstream + ";\n" + block[closing:]
	}
	return strings.TrimSpace(block), nil
}

func indentBlock(source, indent string) string {
	lines := strings.Split(strings.TrimSpace(source), "\n")
	for index, line := range lines {
		lines[index] = indent + strings.TrimRight(line, " \t\r")
	}
	return strings.Join(lines, "\n")
}

func leadingIndent(source string) string {
	firstLine := source
	if newline := strings.IndexByte(firstLine, '\n'); newline >= 0 {
		firstLine = firstLine[:newline]
	}
	return firstLine[:len(firstLine)-len(strings.TrimLeft(firstLine, " \t"))]
}

func directiveIndent(source string) string {
	for _, line := range strings.Split(source, "\n")[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == "}" {
			continue
		}
		return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	}
	return "  "
}
