/*
 * pre.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package pmw

import (
	"strconv"
	"strings"
)

// The preprocessor.
//
// Before a PMW file is music it is text to be rewritten: lines joined where
// they end in three ampersands, comments taken off, macros defined with
// *define and called with an ampersand put in, passages repeated with &*,
// and stretches left out or kept by *if. All of it happens line by line, in
// order, before anything is read as a note — so it is done here first and
// whole, and the reader after it sees only music.

// macro is one *define.
type macro struct {
	body string
	// args says the macro was defined with parentheses, and so takes
	// arguments; defaults are what an argument left out stands for.
	args     bool
	defaults []string
}

type pre struct {
	macros map[string]*macro
	log    *notes
}

// preprocess turns a PMW file into the text its reader reads.
func preprocess(src string, log *notes) string {
	p := &pre{macros: map[string]*macro{}, log: log}
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	// A line ending in &&& goes on with the next, before anything else is
	// looked at.
	src = strings.ReplaceAll(src, "&&&\n", "")

	var out strings.Builder
	// The *if blocks open around this line: whether each is being kept, and
	// whether its *else has been reached.
	type cond struct{ keep, parent, elsed bool }
	var conds []cond
	keeping := func() bool { return len(conds) == 0 || conds[len(conds)-1].keep }

	for _, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if strings.HasPrefix(trimmed, "*") {
			word, rest := cutWord(trimmed[1:])
			switch strings.ToLower(word) {
			case "if":
				parent := keeping()
				conds = append(conds, cond{keep: parent && p.condition(stripComment(rest)), parent: parent})
				continue
			case "else":
				if n := len(conds); n > 0 && !conds[n-1].elsed {
					c := &conds[n-1]
					c.elsed = true
					c.keep = c.parent && !c.keep
				}
				continue
			case "fi":
				if n := len(conds); n > 0 {
					conds = conds[:n-1]
				}
				continue
			}
			if !keeping() {
				continue
			}
			switch strings.ToLower(word) {
			case "define":
				p.define(p.expand(stripComment(rest)))
			case "include":
				p.log.add("*include %s: an included file is not read, so what it holds is missing",
					strings.TrimSpace(stripComment(rest)))
			case "comment":
			default:
				p.log.add("*%s is not a preprocessing directive gscore knows", word)
			}
			continue
		}
		if !keeping() {
			continue
		}
		out.WriteString(p.expand(stripComment(line)))
		out.WriteByte('\n')
	}
	return out.String()
}

// cutWord splits the first word, letters and digits, off a line.
func cutWord(s string) (string, string) {
	i := 0
	for i < len(s) && isAlnum(s[i]) {
		i++
	}
	return s[:i], s[i:]
}

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// stripComment takes off an @ comment, which runs to the end of the line
// from an @ that is not inside a quoted string.
func stripComment(s string) string {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			if quoted {
				i = escapeEnd(s, i) - 1 // an escape inside a string
			}
		case '"':
			quoted = !quoted
		case '@':
			if !quoted {
				return s[:i]
			}
		}
	}
	return s
}

// condition is what an *if asks, taken from left to right with and and or
// as the manual describes. gscore prints the whole score, untransposed and
// in no named format, which settles every question it can be asked.
func (p *pre) condition(s string) bool {
	fields := strings.Fields(s)
	result, joiner := false, ""
	for i := 0; i < len(fields); {
		w := strings.ToLower(fields[i])
		switch w {
		case "and", "or":
			joiner = w
			i++
			continue
		}
		not := false
		if w == "not" {
			not = true
			i++
			if i >= len(fields) {
				break
			}
			w = strings.ToLower(fields[i])
		}
		i++
		var v bool
		switch w {
		case "def", "undef":
			name := ""
			if i < len(fields) {
				name = fields[i]
				i++
			}
			_, defined := p.macros[name]
			v = defined == (w == "def")
		case "score":
			v = true
		case "stave", "staves", "staff", "staffs":
			// A list of staves follows, which is a part being extracted.
			for i < len(fields) && (isDigit(fields[i][0]) || fields[i][0] == ',') {
				i++
			}
		case "transpose":
			if i < len(fields) && (isDigit(fields[i][0]) || fields[i][0] == '-' || fields[i][0] == '+') {
				i++
			}
		}
		if not {
			v = !v
		}
		switch joiner {
		case "and":
			result = result && v
		case "or":
			result = result || v
		default:
			result = v
		}
	}
	return result
}

// define reads a *define line, already expanded, into a macro.
func (p *pre) define(s string) {
	s = strings.TrimLeft(s, " \t")
	name, rest := cutWord(s)
	if name == "" {
		p.log.add("a *define with no name")
		return
	}
	m := &macro{}
	if strings.HasPrefix(rest, "(") {
		m.args = true
		args, n := splitArgs(rest[1:], nil)
		m.defaults = args
		rest = rest[1+n:]
	}
	m.body = strings.TrimLeft(rest, " \t")
	p.macros[name] = m
}

// expand makes the substitutions an ampersand asks for in one line.
func (p *pre) expand(s string) string {
	return p.expandDepth(s, 0)
}

func (p *pre) expandDepth(s string, depth int) string {
	if !strings.Contains(s, "&") {
		return s
	}
	if depth > 50 {
		p.log.add("macros call one another too deeply to follow")
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '&' || i+1 >= len(s) {
			out.WriteByte(c)
			continue
		}
		next := s[i+1]
		switch {
		case next == '&':
			out.WriteByte('&')
			i++
		case next == '*':
			// &*n(argument): the argument, n times over.
			j := i + 2
			k := j
			for k < len(s) && isDigit(s[k]) {
				k++
			}
			count, _ := strconv.Atoi(s[j:k])
			if k >= len(s) || s[k] != '(' {
				p.log.add("an &* repetition without its argument")
				i = k - 1
				continue
			}
			args, n := splitArgs(s[k+1:], func(a string) string { return p.expandDepth(a, depth+1) })
			body := strings.Join(args, ",")
			for r := 0; r < count; r++ {
				out.WriteString(body)
			}
			i = k + n
		case isAlnum(next):
			j := i + 1
			for j < len(s) && isAlnum(s[j]) {
				j++
			}
			name := s[i+1 : j]
			m, ok := p.macros[name]
			if !ok {
				p.log.add("&%s is used and never defined", name)
				i = j - 1
				if j < len(s) && s[j] == ';' {
					i = j
				}
				continue
			}
			var args []string
			if m.args && j < len(s) && s[j] == '(' {
				var n int
				args, n = splitArgs(s[j+1:], func(a string) string { return p.expandDepth(a, depth+1) })
				i = j + n
			} else {
				i = j - 1
				if j < len(s) && s[j] == ';' && !m.args {
					i = j
				}
			}
			out.WriteString(m.apply(args))
		default:
			// Anything else after an ampersand is a mistake, and the
			// ampersand is dropped.
			p.log.add("an & followed by %q", string(next))
		}
	}
	return out.String()
}

// apply puts a call's arguments into the macro's text: &1 for the first,
// and so on, with a semicolon after the number where a digit follows it.
func (m *macro) apply(args []string) string {
	if !m.args {
		return m.body
	}
	b := m.body
	var out strings.Builder
	for i := 0; i < len(b); i++ {
		if b[i] == '&' && i+1 < len(b) && isDigit(b[i+1]) {
			j := i + 1
			for j < len(b) && isDigit(b[j]) {
				j++
			}
			n, _ := strconv.Atoi(b[i+1 : j])
			arg := ""
			if n >= 1 && n <= len(args) {
				arg = args[n-1]
			}
			if arg == "" && n >= 1 && n <= len(m.defaults) {
				arg = m.defaults[n-1]
			}
			out.WriteString(arg)
			i = j - 1
			if j < len(b) && b[j] == ';' {
				i = j
			}
			continue
		}
		out.WriteByte(b[i])
	}
	return out.String()
}

// splitArgs reads a parenthesised argument list whose opening parenthesis
// has been read, returning the arguments and how much of s they took, the
// closing parenthesis included.
//
// Commas inside parentheses or quotes do not divide arguments; an & before
// anything that is not a letter or digit makes that character plain; and an
// & before a name is a macro call, which expand, when it is given, makes.
func splitArgs(s string, expand func(string) string) ([]string, int) {
	var args []string
	var cur strings.Builder
	depth, quoted := 0, false
	finish := func() {
		a := cur.String()
		if expand != nil {
			a = expand(a)
		}
		args = append(args, a)
		cur.Reset()
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '&' && i+1 < len(s) && !isAlnum(s[i+1]) && s[i+1] != '*':
			// Taken literally. A doubled & is kept doubled, so that the
			// expansion of the argument turns it into one.
			if s[i+1] == '&' {
				cur.WriteString("&&")
			} else {
				cur.WriteByte(s[i+1])
			}
			i++
		case c == '"':
			quoted = !quoted
			cur.WriteByte(c)
		case quoted && c == '\\':
			e := escapeEnd(s, i)
			cur.WriteString(s[i:e])
			i = e - 1
		case quoted:
			cur.WriteByte(c)
		case c == '(':
			depth++
			cur.WriteByte(c)
		case c == ')' && depth > 0:
			depth--
			cur.WriteByte(c)
		case c == ')':
			finish()
			return args, i + 1
		case c == ',' && depth == 0:
			finish()
		default:
			cur.WriteByte(c)
		}
	}
	finish()
	return args, len(s)
}
