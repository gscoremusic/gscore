//go:build (darwin || linux || windows) && (amd64 || arm64) && !nosing

/*
 * ort.go
 * gscore - a musical score editor
 *
 * (C) Copyright 2026 Sebastien Tricaud
 *
 * Permission is hereby granted, free of charge, under the terms of the MIT
 * licence; see the LICENSE file at the root of this repository.
 */

package ort

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Where each function sits in the library's table of functions (OrtApi in
// onnxruntime_c_api.h). The table only ever grows at its end, so these
// hold for every version from the one asked for below onwards.
const (
	fnGetErrorMessage                = 2
	fnCreateEnv                      = 3
	fnCreateSession                  = 7
	fnRun                            = 9
	fnCreateSessionOptions           = 10
	fnSetIntraOpNumThreads           = 24
	fnSessionGetInputCount           = 30
	fnSessionGetOutputCount          = 31
	fnSessionGetInputTypeInfo        = 33
	fnSessionGetInputName            = 36
	fnSessionGetOutputName           = 37
	fnCreateTensorWithDataAsOrtValue = 49
	fnGetTensorMutableData           = 51
	fnCastTypeInfoToTensorInfo       = 55
	fnGetTensorElementType           = 60
	fnGetDimensionsCount             = 61
	fnGetDimensions                  = 62
	fnGetTensorShapeElementCount     = 64
	fnGetTensorTypeAndShape          = 65
	fnCreateCpuMemoryInfo            = 69
	fnAllocatorFree                  = 76
	fnGetAllocatorWithDefaultOptions = 78
	fnReleaseStatus                  = 93
	fnReleaseSession                 = 95
	fnReleaseValue                   = 96
	fnReleaseTypeInfo                = 98
	fnReleaseTensorTypeAndShapeInfo  = 99
	fnReleaseSessionOptions          = 100
)

// The version of the interface asked for. An old one on purpose: every
// function above was there by then, and a library is refused only if it is
// older than this, never for being newer.
const apiVersion = 16

// The element types a voice's models use.
const (
	typeFloat = 1
	typeInt32 = 6
	typeInt64 = 7
	typeBool  = 9
)

// Runtime is the library, opened.
type Runtime struct {
	api     uintptr // the table of functions
	env     uintptr
	memory  uintptr // "the numbers are in ordinary memory"
	alloc   uintptr // the library's own allocator, for the names it hands out
	version string
}

var (
	loaded   = map[string]*Runtime{}
	loadedMu sync.Mutex
)

// Available reports that this build can open the library at all.
func Available() bool { return true }

// Load opens the library at a path. Opening the same path again answers the
// one already open: a library is opened once in the life of a program.
func Load(path string) (*Runtime, error) {
	loadedMu.Lock()
	defer loadedMu.Unlock()
	if r := loaded[path]; r != nil {
		return r, nil
	}
	lib, err := openLibrary(path)
	if err != nil {
		return nil, fmt.Errorf("ort: %s could not be opened: %w", path, err)
	}
	getBase, err := findSymbol(lib, "OrtGetApiBase")
	if err != nil {
		return nil, fmt.Errorf("ort: %s is not ONNX Runtime: %w", path, err)
	}
	base, _, _ := purego.SyscallN(getBase)
	if base == 0 {
		return nil, errors.New("ort: the library gave no interface")
	}
	// The base is two functions: the interface of a version, and the
	// version as words.
	r := &Runtime{}
	if v, _, _ := purego.SyscallN(slot(base, 1)); v != 0 {
		r.version = cString(v)
	}
	r.api, _, _ = purego.SyscallN(slot(base, 0), apiVersion)
	if r.api == 0 {
		return nil, fmt.Errorf("ort: ONNX Runtime %s is too old for the singing voices", r.version)
	}
	name := append([]byte("gscore"), 0)
	if err := r.call(fnCreateEnv, 3 /* errors only */, ptr(&name[0]), ptr(&r.env)); err != nil {
		return nil, err
	}
	// OrtArenaAllocator, OrtMemTypeDefault.
	if err := r.call(fnCreateCpuMemoryInfo, 1, 0, ptr(&r.memory)); err != nil {
		return nil, err
	}
	if err := r.call(fnGetAllocatorWithDefaultOptions, ptr(&r.alloc)); err != nil {
		return nil, err
	}
	loaded[path] = r
	return r, nil
}

// Version is the library's version, as it says it.
func (r *Runtime) Version() string { return r.version }

// slot reads one function out of a table of them.
func slot(table uintptr, i int) uintptr {
	return *(*uintptr)(unsafe.Add(*(*unsafe.Pointer)(unsafe.Pointer(&table)), uintptr(i)*unsafe.Sizeof(uintptr(0))))
}

func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

// cString reads the words at an address the library gave.
func cString(at uintptr) string {
	p := *(*unsafe.Pointer)(unsafe.Pointer(&at))
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

// call calls a function of the library that answers with a status: nothing
// when it went well, and otherwise an error with words in it.
func (r *Runtime) call(fn int, args ...uintptr) error {
	status, _, _ := purego.SyscallN(slot(r.api, fn), args...)
	if status == 0 {
		return nil
	}
	msg, _, _ := purego.SyscallN(slot(r.api, fnGetErrorMessage), status)
	err := errors.New("ort: " + cString(msg))
	purego.SyscallN(slot(r.api, fnReleaseStatus), status)
	return err
}

// Session is one model, loaded and ready to be run. Running it from
// several goroutines at once is allowed.
type Session struct {
	r       *Runtime
	session uintptr
	inputs  []string
	outputs []string
	ranks   []int // how many dimensions each input has
	// The names again as the library wants them: ended with a nought, and
	// kept here so they stay where they are for as long as the session does.
	inNames, outNames [][]byte
}

// NewSession loads a model from a file. threads is how many threads one run
// may use, and nought leaves it to the library.
func (r *Runtime) NewSession(path string, threads int) (*Session, error) {
	var options uintptr
	if err := r.call(fnCreateSessionOptions, ptr(&options)); err != nil {
		return nil, err
	}
	defer purego.SyscallN(slot(r.api, fnReleaseSessionOptions), options)
	if threads > 0 {
		if err := r.call(fnSetIntraOpNumThreads, options, uintptr(threads)); err != nil {
			return nil, err
		}
	}
	name, keep := modelPath(path)
	s := &Session{r: r}
	err := r.call(fnCreateSession, r.env, name, options, ptr(&s.session))
	runtime.KeepAlive(keep)
	if err != nil {
		return nil, fmt.Errorf("%w (%s)", err, path)
	}
	var e error
	if s.inputs, e = s.names(fnSessionGetInputCount, fnSessionGetInputName); e != nil {
		s.Close()
		return nil, e
	}
	if s.outputs, e = s.names(fnSessionGetOutputCount, fnSessionGetOutputName); e != nil {
		s.Close()
		return nil, e
	}
	for i, n := range s.inputs {
		s.inNames = append(s.inNames, append([]byte(n), 0))
		s.ranks = append(s.ranks, s.rank(i))
	}
	for _, n := range s.outputs {
		s.outNames = append(s.outNames, append([]byte(n), 0))
	}
	return s, nil
}

func (s *Session) names(count, name int) ([]string, error) {
	var n uintptr
	if err := s.r.call(count, s.session, ptr(&n)); err != nil {
		return nil, err
	}
	out := make([]string, 0, n)
	for i := uintptr(0); i < n; i++ {
		var at uintptr
		if err := s.r.call(name, s.session, i, s.r.alloc, ptr(&at)); err != nil {
			return nil, err
		}
		out = append(out, cString(at))
		s.r.call(fnAllocatorFree, s.r.alloc, at)
	}
	return out, nil
}

// rank is how many dimensions an input has, or -1 where the model does not
// say.
func (s *Session) rank(i int) int {
	var info, tensor, dims uintptr
	if err := s.r.call(fnSessionGetInputTypeInfo, s.session, uintptr(i), ptr(&info)); err != nil {
		return -1
	}
	defer purego.SyscallN(slot(s.r.api, fnReleaseTypeInfo), info)
	// The tensor's description belongs to the type's and goes with it.
	if err := s.r.call(fnCastTypeInfoToTensorInfo, info, ptr(&tensor)); err != nil || tensor == 0 {
		return -1
	}
	if err := s.r.call(fnGetDimensionsCount, tensor, ptr(&dims)); err != nil {
		return -1
	}
	return int(dims)
}

// Rank is how many dimensions the input of this name has: nought for a
// single number. It is -1 for an input the model does not have.
func (s *Session) Rank(name string) int {
	for i, n := range s.inputs {
		if n == name {
			return s.ranks[i]
		}
	}
	return -1
}

// Inputs is what the model takes, by name, in its own order.
func (s *Session) Inputs() []string { return s.inputs }

// Outputs is what the model gives, by name, in its own order.
func (s *Session) Outputs() []string { return s.outputs }

// Takes reports whether the model has an input of this name. The voices
// differ in what their models ask for, and asking the model is how to know.
func (s *Session) Takes(name string) bool {
	for _, n := range s.inputs {
		if n == name {
			return true
		}
	}
	return false
}

// Close lets the model go.
func (s *Session) Close() {
	if s != nil && s.session != 0 {
		purego.SyscallN(slot(s.r.api, fnReleaseSession), s.session)
		s.session = 0
	}
}

// Run runs the model on its inputs, by name, and answers every output, by
// name. An input the model takes and was not given is an error that says
// which; one it was given and does not take is left out.
func (s *Session) Run(in map[string]*Tensor) (map[string]*Tensor, error) {
	if s.session == 0 {
		return nil, errors.New("ort: the model is closed")
	}
	// The numbers are handed over where they lie, so they are pinned for
	// the length of the run.
	var pin runtime.Pinner
	defer pin.Unpin()
	values := make([]uintptr, len(s.inputs))
	defer func() {
		for _, v := range values {
			if v != 0 {
				purego.SyscallN(slot(s.r.api, fnReleaseValue), v)
			}
		}
	}()
	inNames := make([]uintptr, len(s.inputs))
	for i, name := range s.inputs {
		t := in[name]
		if t == nil {
			return nil, fmt.Errorf("ort: the model wants %q and was not given it", name)
		}
		if err := t.check(name); err != nil {
			return nil, err
		}
		var data unsafe.Pointer
		var size, kind uintptr
		switch {
		case t.F != nil:
			data, size, kind = unsafe.Pointer(&t.F[0]), uintptr(len(t.F))*4, typeFloat
		case t.I != nil:
			data, size, kind = unsafe.Pointer(&t.I[0]), uintptr(len(t.I))*8, typeInt64
		case t.I32 != nil:
			data, size, kind = unsafe.Pointer(&t.I32[0]), uintptr(len(t.I32))*4, typeInt32
		default:
			data, size, kind = unsafe.Pointer(&t.B[0]), uintptr(len(t.B)), typeBool
		}
		pin.Pin(data)
		var shape uintptr
		if len(t.Shape) > 0 {
			pin.Pin(&t.Shape[0])
			shape = ptr(&t.Shape[0])
		}
		if err := s.r.call(fnCreateTensorWithDataAsOrtValue, s.r.memory, uintptr(data), size,
			shape, uintptr(len(t.Shape)), kind, ptr(&values[i])); err != nil {
			return nil, err
		}
		inNames[i] = ptr(&s.inNames[i][0])
	}
	outNames := make([]uintptr, len(s.outputs))
	for i := range s.outputs {
		outNames[i] = ptr(&s.outNames[i][0])
	}
	results := make([]uintptr, len(s.outputs))
	defer func() {
		for _, v := range results {
			if v != 0 {
				purego.SyscallN(slot(s.r.api, fnReleaseValue), v)
			}
		}
	}()
	err := s.r.call(fnRun, s.session, 0,
		ptr(&inNames[0]), ptr(&values[0]), uintptr(len(values)),
		ptr(&outNames[0]), uintptr(len(outNames)), ptr(&results[0]))
	runtime.KeepAlive(in)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*Tensor, len(results))
	for i, v := range results {
		t, err := s.r.read(v)
		if err != nil {
			return nil, fmt.Errorf("%w (output %q)", err, s.outputs[i])
		}
		out[s.outputs[i]] = t
	}
	return out, nil
}

// read copies a tensor the library made into one of ours.
func (r *Runtime) read(value uintptr) (*Tensor, error) {
	var info uintptr
	if err := r.call(fnGetTensorTypeAndShape, value, ptr(&info)); err != nil {
		return nil, err
	}
	defer purego.SyscallN(slot(r.api, fnReleaseTensorTypeAndShapeInfo), info)
	var kind int32
	var dims, count uintptr
	if err := r.call(fnGetTensorElementType, info, ptr(&kind)); err != nil {
		return nil, err
	}
	if err := r.call(fnGetDimensionsCount, info, ptr(&dims)); err != nil {
		return nil, err
	}
	if err := r.call(fnGetTensorShapeElementCount, info, ptr(&count)); err != nil {
		return nil, err
	}
	t := &Tensor{Shape: make([]int64, dims)}
	if dims > 0 {
		if err := r.call(fnGetDimensions, info, ptr(&t.Shape[0]), dims); err != nil {
			return nil, err
		}
	}
	var at uintptr
	if count > 0 {
		if err := r.call(fnGetTensorMutableData, value, ptr(&at)); err != nil {
			return nil, err
		}
	}
	data := *(*unsafe.Pointer)(unsafe.Pointer(&at))
	switch kind {
	case typeFloat:
		t.F = make([]float32, count)
		if count > 0 {
			copy(t.F, unsafe.Slice((*float32)(data), count))
		}
	case typeInt64:
		t.I = make([]int64, count)
		if count > 0 {
			copy(t.I, unsafe.Slice((*int64)(data), count))
		}
	case typeInt32:
		t.I32 = make([]int32, count)
		if count > 0 {
			copy(t.I32, unsafe.Slice((*int32)(data), count))
		}
	case typeBool:
		t.B = make([]bool, count)
		if count > 0 {
			copy(t.B, unsafe.Slice((*bool)(data), count))
		}
	default:
		return nil, fmt.Errorf("ort: a tensor of a kind the voices do not use (%d)", kind)
	}
	return t, nil
}
