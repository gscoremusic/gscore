/*
 * yaml.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package singing

import (
	"bufio"
	"os"
	"strconv"
	"strings"
)

// A voice describes itself in a handful of small YAML files. They use very
// little of YAML — keys and values, a level or two of nesting, lists of
// plain words — and that little is what is read here, so that gscore need
// not carry a whole YAML reader for it.

// config is one such file: a key is a word, a value is a scalar as written
// (string), a list of scalars ([]string) or another config.
type config map[string]any

// readConfig reads a file. One that is not there is an empty config.
func readConfig(path string) config {
	f, err := os.Open(path)
	if err != nil {
		return config{}
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<16), 1<<22)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return parseConfig(lines)
}

type yamlLine struct {
	indent int
	text   string
}

func parseConfig(raw []string) config {
	var lines []yamlLine
	for i, l := range raw {
		if i == 0 {
			l = strings.TrimPrefix(l, "\ufeff")
		}
		l = strings.TrimRight(l, " \t\r")
		body := strings.TrimLeft(l, " ")
		if body == "" || strings.HasPrefix(body, "#") || body == "---" {
			continue
		}
		lines = append(lines, yamlLine{indent: len(l) - len(body), text: body})
	}
	at := 0
	return parseMap(lines, &at, 0)
}

// parseMap reads the keys at one indent.
func parseMap(lines []yamlLine, at *int, indent int) config {
	out := config{}
	for *at < len(lines) {
		l := lines[*at]
		if l.indent < indent || strings.HasPrefix(l.text, "- ") || l.text == "-" {
			break
		}
		key, rest, ok := strings.Cut(l.text, ":")
		if !ok {
			*at++
			continue
		}
		key = unquote(strings.TrimSpace(key))
		rest = strings.TrimSpace(stripComment(rest))
		*at++
		switch {
		case rest != "":
			if strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]") {
				out[key] = inlineList(rest)
			} else {
				out[key] = unquote(rest)
			}
		case *at < len(lines) && (strings.HasPrefix(lines[*at].text, "- ") || lines[*at].text == "-") && lines[*at].indent >= l.indent:
			// A list: of words, which is all a voice's files have here.
			var list []string
			for *at < len(lines) && (strings.HasPrefix(lines[*at].text, "- ") || lines[*at].text == "-") && lines[*at].indent >= l.indent {
				list = append(list, unquote(strings.TrimSpace(stripComment(strings.TrimPrefix(lines[*at].text, "-")))))
				*at++
				// Whatever hangs under an item is not a word, and is passed over.
				for *at < len(lines) && lines[*at].indent > l.indent && !strings.HasPrefix(lines[*at].text, "- ") {
					*at++
				}
			}
			out[key] = list
		case *at < len(lines) && lines[*at].indent > l.indent:
			out[key] = parseMap(lines, at, lines[*at].indent)
		default:
			out[key] = ""
		}
	}
	return out
}

func stripComment(s string) string {
	if i := strings.Index(s, " #"); i >= 0 && !strings.ContainsAny(s[:i], `"'`) {
		return s[:i]
	}
	return s
}

func unquote(s string) string {
	if len(s) >= 2 {
		if s[0] == '"' && s[len(s)-1] == '"' {
			if u, err := strconv.Unquote(s); err == nil {
				return u
			}
			return s[1 : len(s)-1]
		}
		if s[0] == '\'' && s[len(s)-1] == '\'' {
			return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
		}
	}
	return s
}

func inlineList(s string) []string {
	var out []string
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '[' || s[len(s)-1] != ']' {
		return nil
	}
	for _, item := range strings.Split(s[1:len(s)-1], ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, unquote(item))
		}
	}
	return out
}

func (c config) str(key string) string {
	s, _ := c[key].(string)
	return s
}

func (c config) flag(key string) bool {
	return strings.EqualFold(c.str(key), "true")
}

func (c config) number(key string, otherwise float64) float64 {
	if v, err := strconv.ParseFloat(c.str(key), 64); err == nil {
		return v
	}
	return otherwise
}

func (c config) list(key string) []string {
	l, _ := c[key].([]string)
	return l
}

func (c config) within(key string) config {
	m, _ := c[key].(config)
	return m
}
