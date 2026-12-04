// Command plaingen writes plain Go structs for every message the
// WorkspacePresenter service carries, so the wasm worker can serve the
// presenter without linking the protobuf runtime (#140).
//
// gen/go/sdl/v1/plain holds the structs. Their json tags reproduce protojson's
// output: lowerCamel names, zero values left out, int64 as strings, a oneof as
// one optional field per case, and google.protobuf.Timestamp as RFC 3339.
// gen/go/sdl/v1/plain/protoconv converts between them and the protos, for the
// server; the worker must not import it.
//
// Run it after buf generate, from the repo root: go run ./tools/plaingen
package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	_ "github.com/panyam/sdl/gen/go/sdl/v1/models"
	svc "github.com/panyam/sdl/gen/go/sdl/v1/services"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

const (
	plainDir     = "gen/go/sdl/v1/plain"
	protoconvDir = "gen/go/sdl/v1/plain/protoconv"
	timestamp    = "google.protobuf.Timestamp"
)

type field struct {
	desc     protoreflect.FieldDescriptor
	goName   string // the plain struct's field, also the proto struct's
	oneof    string // the proto struct's oneof field, for a oneof case
	wrapper  string // the proto oneof wrapper type, for a oneof case
	jsonName string
}

type message struct {
	desc   protoreflect.MessageDescriptor
	goName string
	fields []field
}

func main() {
	msgs := collect()
	write(filepath.Join(plainDir, "plain.go"), plainFile(msgs))
	write(filepath.Join(plainDir, "timestamp.go"), timestampSrc)
	write(filepath.Join(protoconvDir, "protoconv.go"), protoconvFile(msgs))
}

func write(path string, src []byte) {
	out, err := format.Source(src)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n%s", path, err, src)
		os.Exit(1)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		panic(err)
	}
}

// collect walks every message the service's methods reach, in name order.
func collect() []*message {
	seen := map[protoreflect.FullName]*message{}
	var walk func(protoreflect.MessageDescriptor)
	walk = func(md protoreflect.MessageDescriptor) {
		if md.IsMapEntry() {
			if v := md.Fields().ByNumber(2).Message(); v != nil {
				walk(v)
			}
			return
		}
		if md.FullName() == timestamp || seen[md.FullName()] != nil {
			return
		}
		m := describe(md)
		seen[md.FullName()] = m
		for _, f := range m.fields {
			if f.desc.Message() != nil {
				walk(f.desc.Message())
			}
			if f.desc.Enum() != nil {
				panic(fmt.Sprintf("%s: enums are not supported yet", f.desc.FullName()))
			}
		}
	}
	methods := svc.File_sdl_v1_services_presenter_proto.Services().ByName("WorkspacePresenter").Methods()
	for i := range methods.Len() {
		walk(methods.Get(i).Input())
		walk(methods.Get(i).Output())
	}
	var out []*message
	for _, m := range seen {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].goName < out[j].goName })
	return out
}

// describe reads md's Go names from its registered Go type, so they match
// protoc-gen-go's exactly.
func describe(md protoreflect.MessageDescriptor) *message {
	mt, err := protoregistry.GlobalTypes.FindMessageByName(md.FullName())
	if err != nil {
		panic(err)
	}
	t := reflect.TypeOf(mt.New().Interface()).Elem()
	byName := map[string]string{}
	oneofField := map[string]string{}
	for i := range t.NumField() {
		sf := t.Field(i)
		if tag, ok := sf.Tag.Lookup("protobuf"); ok {
			byName[tagName(tag)] = sf.Name
		}
		if o, ok := sf.Tag.Lookup("protobuf_oneof"); ok {
			oneofField[o] = sf.Name
		}
	}
	m := &message{desc: md, goName: t.Name()}
	fs := md.Fields()
	for i := range fs.Len() {
		fd := fs.Get(i)
		f := field{desc: fd, jsonName: fd.JSONName()}
		if o := fd.ContainingOneof(); o != nil && !o.IsSynthetic() {
			f.oneof = oneofField[string(o.Name())]
			f.goName, f.wrapper = oneofCase(mt, fd)
		} else {
			f.goName = byName[string(fd.Name())]
		}
		if f.goName == "" {
			panic(fmt.Sprintf("%s: no Go field", fd.FullName()))
		}
		if fd.HasOptionalKeyword() {
			panic(fmt.Sprintf("%s: optional fields are not supported yet", fd.FullName()))
		}
		m.fields = append(m.fields, f)
	}
	return m
}

func tagName(tag string) string {
	for _, part := range strings.Split(tag, ",") {
		if v, ok := strings.CutPrefix(part, "name="); ok {
			return v
		}
	}
	return ""
}

// oneofCase sets fd on a new message and reads back the wrapper type the
// oneof field then holds, and that wrapper's one field.
func oneofCase(mt protoreflect.MessageType, fd protoreflect.FieldDescriptor) (goName, wrapper string) {
	m := mt.New()
	m.Set(fd, m.NewField(fd))
	v := reflect.ValueOf(m.Interface()).Elem()
	for i := range v.NumField() {
		if _, ok := v.Type().Field(i).Tag.Lookup("protobuf_oneof"); ok && !v.Field(i).IsNil() {
			w := v.Field(i).Elem().Type().Elem()
			return w.Field(0).Name, w.Name()
		}
	}
	panic(fmt.Sprintf("%s: oneof wrapper not found", fd.FullName()))
}

// goType is a value's plain Go type: kd for a field's element, a map's value
// or a list's item.
func goType(fd protoreflect.FieldDescriptor) string {
	switch fd.Kind() {
	case protoreflect.StringKind:
		return "string"
	case protoreflect.BoolKind:
		return "bool"
	case protoreflect.Int32Kind:
		return "int32"
	case protoreflect.Int64Kind:
		return "int64"
	case protoreflect.DoubleKind:
		return "float64"
	case protoreflect.MessageKind:
		if fd.Message().FullName() == timestamp {
			return "*Timestamp"
		}
		return "*" + goNameOf(fd.Message())
	}
	panic(fmt.Sprintf("%s: kind %s is not supported yet", fd.FullName(), fd.Kind()))
}

func goNameOf(md protoreflect.MessageDescriptor) string {
	mt, err := protoregistry.GlobalTypes.FindMessageByName(md.FullName())
	if err != nil {
		panic(err)
	}
	return reflect.TypeOf(mt.New().Interface()).Elem().Name()
}

func fieldType(fd protoreflect.FieldDescriptor) string {
	switch {
	case fd.IsMap():
		return "map[" + goType(fd.MapKey()) + "]" + goType(fd.MapValue())
	case fd.IsList():
		return "[]" + goType(fd)
	}
	return goType(fd)
}

func plainFile(msgs []*message) []byte {
	var b bytes.Buffer
	b.WriteString(header)
	b.WriteString(`// Package plain holds plain Go structs for the messages the WorkspacePresenter
// service carries. Their JSON is protojson's, so the page's Connect client
// reads them as it reads the protos, and the wasm worker links no protobuf
// runtime (#140). tools/plaingen writes this file.
package plain

`)
	for _, m := range msgs {
		fmt.Fprintf(&b, "// %s is %s.\ntype %s struct {\n", m.goName, m.desc.FullName(), m.goName)
		for _, f := range m.fields {
			opts := ",omitempty"
			if f.desc.Kind() == protoreflect.Int64Kind && !f.desc.IsList() && !f.desc.IsMap() {
				opts += ",string"
			}
			fmt.Fprintf(&b, "\t%s %s `json:\"%s%s\"`\n", f.goName, fieldType(f.desc), f.jsonName, opts)
		}
		b.WriteString("}\n\n")
	}
	return b.Bytes()
}

func protoconvFile(msgs []*message) []byte {
	var b bytes.Buffer
	b.WriteString(header)
	b.WriteString(`// Package protoconv converts between the plain structs and the protos, for
// code that speaks the protos on the server. The wasm worker must not import
// it, since it links the protobuf runtime (#140). tools/plaingen writes this
// file.
package protoconv

import (
	"github.com/panyam/sdl/gen/go/sdl/v1/plain"
	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ = timestamppb.New

`)
	for _, m := range msgs {
		n := m.goName
		fmt.Fprintf(&b, "// %sToProto converts p, and nil to nil.\nfunc %sToProto(p *plain.%s) *protos.%s {\n\tif p == nil {\n\t\treturn nil\n\t}\n\tout := &protos.%s{\n", n, n, n, n, n)
		for _, f := range m.fields {
			if f.oneof == "" {
				fmt.Fprintf(&b, "\t\t%s: %s,\n", f.goName, conv(f.desc, "p."+f.goName, "ToProto"))
			}
		}
		b.WriteString("\t}\n")
		for _, f := range m.fields {
			if f.oneof != "" {
				fmt.Fprintf(&b, "\tif p.%s != nil {\n\t\tout.%s = &protos.%s{%s: %s}\n\t}\n", f.goName, f.oneof, f.wrapper, f.goName, conv(f.desc, "p."+f.goName, "ToProto"))
			}
		}
		b.WriteString("\treturn out\n}\n\n")

		fmt.Fprintf(&b, "// %sFromProto converts p, and nil to nil.\nfunc %sFromProto(p *protos.%s) *plain.%s {\n\tif p == nil {\n\t\treturn nil\n\t}\n\tout := &plain.%s{\n", n, n, n, n, n)
		for _, f := range m.fields {
			if f.oneof == "" {
				fmt.Fprintf(&b, "\t\t%s: %s,\n", f.goName, conv(f.desc, "p."+f.goName, "FromProto"))
			}
		}
		b.WriteString("\t}\n")
		for _, f := range m.fields {
			if f.oneof != "" {
				fmt.Fprintf(&b, "\tif w, ok := p.%s.(*protos.%s); ok {\n\t\tout.%s = %s\n\t}\n", f.oneof, f.wrapper, f.goName, conv(f.desc, "w."+f.goName, "FromProto"))
			}
		}
		b.WriteString("\treturn out\n}\n\n")
	}
	b.WriteString("// FromProtoAny converts any message the presenter carries to a pointer to its\n// plain struct. It reports false for any other message.\nfunc FromProtoAny(m any) (any, bool) {\n\tswitch m := m.(type) {\n")
	for _, m := range msgs {
		fmt.Fprintf(&b, "\tcase *protos.%s:\n\t\treturn %sFromProto(m), true\n", m.goName, m.goName)
	}
	b.WriteString("\t}\n\treturn nil, false\n}\n\n")
	b.WriteString("// ToProtoAny converts a pointer to a plain struct to its proto. It reports\n// false for anything else.\nfunc ToProtoAny(p any) (any, bool) {\n\tswitch p := p.(type) {\n")
	for _, m := range msgs {
		fmt.Fprintf(&b, "\tcase *plain.%s:\n\t\treturn %sToProto(p), true\n", m.goName, m.goName)
	}
	b.WriteString("\t}\n\treturn nil, false\n}\n\n")
	b.WriteString(convHelpers)
	return b.Bytes()
}

// conv is the expression that converts expr, a value of fd, in direction dir.
func conv(fd protoreflect.FieldDescriptor, expr, dir string) string {
	one := func(fd protoreflect.FieldDescriptor) string {
		if fd.Kind() != protoreflect.MessageKind {
			return ""
		}
		if fd.Message().FullName() == timestamp {
			return "timestamp" + dir
		}
		return goNameOf(fd.Message()) + dir
	}
	switch {
	case fd.IsMap():
		if f := one(fd.MapValue()); f != "" {
			return fmt.Sprintf("convertMap(%s, %s)", expr, f)
		}
		return fmt.Sprintf("copyMap(%s)", expr)
	case fd.IsList():
		if f := one(fd); f != "" {
			return fmt.Sprintf("convertList(%s, %s)", expr, f)
		}
		return fmt.Sprintf("copyList(%s)", expr)
	}
	if f := one(fd); f != "" {
		return fmt.Sprintf("%s(%s)", f, expr)
	}
	return expr
}

//go:embed timestamp.go.tmpl
var timestampSrc []byte

const header = "// Code generated by tools/plaingen. DO NOT EDIT.\n\n"

const convHelpers = `func timestampToProto(t *plain.Timestamp) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(t.Time)
}

func timestampFromProto(t *timestamppb.Timestamp) *plain.Timestamp {
	if t == nil {
		return nil
	}
	return &plain.Timestamp{Time: t.AsTime()}
}

func convertList[A, B any](in []A, f func(A) B) []B {
	if in == nil {
		return nil
	}
	out := make([]B, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

func copyList[A any](in []A) []A {
	if in == nil {
		return nil
	}
	return append([]A(nil), in...)
}

func convertMap[K comparable, A, B any](in map[K]A, f func(A) B) map[K]B {
	if in == nil {
		return nil
	}
	out := make(map[K]B, len(in))
	for k, v := range in {
		out[k] = f(v)
	}
	return out
}

func copyMap[K comparable, V any](in map[K]V) map[K]V {
	if in == nil {
		return nil
	}
	out := make(map[K]V, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
`
