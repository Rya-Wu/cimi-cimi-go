package main

import "strings"

// splitFrontmatter separates a leading YAML block. An unterminated opening
// rule is ordinary Markdown.
func splitFrontmatter(text string) (source, body string, ok bool) {
	s := strings.TrimPrefix(text, "\uFEFF")
	if !strings.HasPrefix(s, "---") {
		return "", "", false
	}
	line, rest, found := cutLine(s)
	if !found || strings.TrimSpace(line) != "---" {
		return "", "", false
	}
	var b strings.Builder
	for {
		line, next, found := cutLine(rest)
		if !found {
			return "", "", false
		}
		trim := strings.TrimSpace(line)
		if trim == "---" || trim == "..." {
			return strings.TrimRight(b.String(), "\n"), next, true
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(strings.TrimRight(line, "\r"))
		rest = next
	}
}

func cutLine(s string) (line, rest string, found bool) {
	i := strings.IndexAny(s, "\r\n")
	if i < 0 {
		return "", "", false
	}
	line = s[:i]
	rest = s[i+1:]
	if strings.HasPrefix(s[i:], "\r\n") {
		rest = s[i+2:]
	}
	return line, rest, true
}

// frontmatterFields reads a top-level mapping. Non-mapping or broken YAML
// is verbatim. A comment-only block is empty.
func frontmatterFields(source string) (keys, values []string, verbatim, empty bool) {
	if strings.TrimSpace(source) == "" {
		return nil, nil, false, true
	}
	lines := strings.Split(source, "\n")
	content := false
	for _, line := range lines {
		trim := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		content = true
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if len(values) == 0 {
				return nil, nil, true, false
			}
			values[len(values)-1] = strings.TrimSpace(values[len(values)-1] + " " + trim)
			continue
		}
		if strings.HasPrefix(trim, "-") || trim == "~" || !strings.Contains(trim, ":") {
			return nil, nil, true, false
		}
		key, value, _ := strings.Cut(trim, ":")
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" || (strings.Contains(value, "[") && !strings.Contains(value, "]")) {
			return nil, nil, true, false
		}
		keys = append(keys, key)
		values = append(values, value)
	}
	if !content {
		return nil, nil, false, true
	}
	return keys, values, false, false
}
