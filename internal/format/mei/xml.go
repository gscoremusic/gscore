/*
 * xml.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 *
 * An MEI file as a tree of elements.
 *
 * MEI nests deeply and says one thing several ways — an accidental as an
 * attribute of its note or as an element inside it, a meter on the score's
 * definition or in a meterSig of its own — and the three releases in
 * circulation say some of it differently again. A tree that can be walked
 * and asked is a better fit for that than a fixed set of structs that would
 * have to be written for each of them.
 */

package mei

import (
	"encoding/xml"
	"io"
	"strings"
)

// node is one element: its name without the namespace, its attributes by
// their local names, and what is inside it.
type node struct {
	name     string
	attrs    map[string]string
	children []*node
	// text is the character data directly inside it, in order with the
	// children; see textOf.
	parts []any // string or *node
}

func parseTree(r io.Reader) (*node, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	var stack []*node
	var root *node
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			if root != nil {
				return root, err // what was read before the damage
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.children = append(top.children, n)
				top.parts = append(top.parts, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				top.parts = append(top.parts, string(t))
			}
		}
	}
	return root, nil
}

func (n *node) attr(k string) string {
	if n == nil {
		return ""
	}
	return strings.TrimSpace(n.attrs[k])
}

// child is the first child of a name.
func (n *node) child(name string) *node {
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

// all is every child of a name.
func (n *node) all(name string) []*node {
	var out []*node
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name == name {
			out = append(out, c)
		}
	}
	return out
}

// find is the first element of a name anywhere below.
func (n *node) find(name string) *node {
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name == name {
			return c
		}
		if f := c.find(name); f != nil {
			return f
		}
	}
	return nil
}

// textOf is the words in an element and everything inside it, a line
// break where it says so, the spaces between words made single.
func textOf(n *node) string {
	var b strings.Builder
	var walk func(*node)
	walk = func(n *node) {
		for _, p := range n.parts {
			switch v := p.(type) {
			case string:
				b.WriteString(v)
			case *node:
				if v.name == "lb" {
					b.WriteString("\n")
					continue
				}
				walk(v)
			}
		}
	}
	if n != nil {
		walk(n)
	}
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// id is an element's xml:id.
func (n *node) id() string { return n.attr("id") }

// ref is the id a pointer such as startid="#n123" names.
func ref(s string) string { return strings.TrimPrefix(strings.TrimSpace(s), "#") }
