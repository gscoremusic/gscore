/*
 * tensor.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

// Package ort runs ONNX models through ONNX Runtime, the library the
// singing voices are made for.
//
// The library is not part of gscore and is not linked into it. It is a
// file found on the disk when somebody asks for a sung staff, opened then,
// and called through its C interface without a C compiler having been
// involved in building gscore — which is what keeps every build of gscore
// the plain `go build` it is. A gscore with no such file plays a sung
// staff on its instrument, as it always did.
//
// Only what the voices need is here: open a model, ask what it takes and
// gives, run it on tensors of floats, whole numbers and booleans.
package ort

import "fmt"

// Tensor is a block of numbers with a shape: what goes into a model and
// what comes out. One of F, I, I32 and B holds the numbers, row by row.
type Tensor struct {
	Shape []int64
	F     []float32
	I     []int64
	I32   []int32
	B     []bool
}

// Floats is a tensor of floats. With no shape given it is one row.
func Floats(v []float32, shape ...int64) *Tensor {
	return &Tensor{Shape: shapeOr(shape, len(v)), F: v}
}

// Ints is a tensor of whole numbers. With no shape given it is one row.
func Ints(v []int64, shape ...int64) *Tensor {
	return &Tensor{Shape: shapeOr(shape, len(v)), I: v}
}

// Ints32 is a tensor of whole numbers of the shorter kind, which is what
// the models that say how a word is pronounced count in. With no shape
// given it is one row.
func Ints32(v []int32, shape ...int64) *Tensor {
	return &Tensor{Shape: shapeOr(shape, len(v)), I32: v}
}

// Bools is a tensor of booleans. With no shape given it is one row.
func Bools(v []bool, shape ...int64) *Tensor {
	return &Tensor{Shape: shapeOr(shape, len(v)), B: v}
}

// Float is a single float, with no shape at all.
func Float(v float32) *Tensor { return &Tensor{Shape: []int64{}, F: []float32{v}} }

// Int is a single whole number, with no shape at all.
func Int(v int64) *Tensor { return &Tensor{Shape: []int64{}, I: []int64{v}} }

func shapeOr(shape []int64, n int) []int64 {
	if len(shape) > 0 {
		return shape
	}
	return []int64{1, int64(n)}
}

// Len is how many numbers the shape says there are.
func (t *Tensor) Len() int {
	n := 1
	for _, d := range t.Shape {
		n *= int(d)
	}
	return n
}

// check reports a tensor whose numbers do not fill its shape.
func (t *Tensor) check(name string) error {
	have := len(t.F) + len(t.I) + len(t.I32) + len(t.B)
	if have != t.Len() || have == 0 {
		return fmt.Errorf("ort: %s holds %d numbers and its shape %v wants %d", name, have, t.Shape, t.Len())
	}
	return nil
}
