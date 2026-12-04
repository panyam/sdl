package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/panyam/sdl/gen/go/sdl/v1/plain/protoconv"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TestPlainJSONMatchesProtojson checks every message the presenter carries:
// the plain struct's JSON decodes to the same value as protojson's, and
// protojson's JSON read into the plain struct converts back to the same proto.
// Each oneof case gets its own sample, and so does the empty message.
func TestPlainJSONMatchesProtojson(t *testing.T) {
	msgs := collect()
	require.NotEmpty(t, msgs)
	for _, m := range msgs {
		for i, sample := range samples(t, m.desc) {
			t.Run(fmt.Sprintf("%s/%d", m.goName, i), func(t *testing.T) {
				want, err := protojson.Marshal(sample)
				require.NoError(t, err)

				p, ok := protoconv.FromProtoAny(sample)
				require.True(t, ok)
				got, err := json.Marshal(p)
				require.NoError(t, err)
				require.Equal(t, decode(t, want), decode(t, got), "protojson %s\nplain     %s", want, got)

				back := reflect.New(reflect.TypeOf(p).Elem()).Interface()
				require.NoError(t, json.Unmarshal(want, back))
				round, ok := protoconv.ToProtoAny(back)
				require.True(t, ok)
				require.Empty(t, cmpDiff(sample, round.(proto.Message)))
			})
		}
	}
}

func decode(t *testing.T, b []byte) any {
	var v any
	require.NoError(t, json.Unmarshal(b, &v))
	return v
}

func cmpDiff(a, b proto.Message) string {
	if proto.Equal(a, b) {
		return ""
	}
	return fmt.Sprintf("%v\n!=\n%v", a, b)
}

// samples returns md's empty message, then one fully set message per oneof
// case, or one fully set message when md has no oneof.
func samples(t *testing.T, md protoreflect.MessageDescriptor) []proto.Message {
	mt, err := protoregistry.GlobalTypes.FindMessageByName(md.FullName())
	require.NoError(t, err)
	out := []proto.Message{mt.New().Interface()}
	cases := 1
	for i := range md.Oneofs().Len() {
		if o := md.Oneofs().Get(i); !o.IsSynthetic() {
			cases = max(cases, o.Fields().Len())
		}
	}
	for c := range cases {
		m := mt.New()
		fill(m, c, 0)
		out = append(out, m.Interface())
	}
	return out
}

// fill sets every field of m, taking case c of each oneof, down to depth 3.
func fill(m protoreflect.Message, c, depth int) {
	if m.Descriptor().FullName() == "google.protobuf.Timestamp" {
		ts := timestamppb.New(time.Date(2026, 12, 4, 10, 30, 0, 123_000_000+c, time.UTC))
		m.Set(m.Descriptor().Fields().ByName("seconds"), protoreflect.ValueOfInt64(ts.Seconds))
		m.Set(m.Descriptor().Fields().ByName("nanos"), protoreflect.ValueOfInt32(ts.Nanos))
		return
	}
	fs := m.Descriptor().Fields()
	for i := range fs.Len() {
		fd := fs.Get(i)
		if o := fd.ContainingOneof(); o != nil && !o.IsSynthetic() && o.Fields().Get(c%o.Fields().Len()) != fd {
			continue
		}
		switch {
		case fd.IsMap():
			mp := m.Mutable(fd).Map()
			for k := range 2 {
				key := protoreflect.ValueOfString(fmt.Sprintf("k%d", k)).MapKey()
				if fd.MapValue().Kind() == protoreflect.MessageKind {
					if depth < 3 {
						v := mp.NewValue()
						fill(v.Message(), c, depth+1)
						mp.Set(key, v)
					}
				} else {
					mp.Set(key, scalar(fd.MapValue(), k))
				}
			}
		case fd.IsList():
			l := m.Mutable(fd).List()
			for k := range 2 {
				if fd.Kind() == protoreflect.MessageKind {
					if depth < 3 {
						v := l.NewElement()
						fill(v.Message(), c, depth+1)
						l.Append(v)
					}
				} else {
					l.Append(scalar(fd, k))
				}
			}
		case fd.Kind() == protoreflect.MessageKind:
			if depth < 3 {
				fill(m.Mutable(fd).Message(), c, depth+1)
			}
		default:
			m.Set(fd, scalar(fd, 1))
		}
	}
}

func scalar(fd protoreflect.FieldDescriptor, k int) protoreflect.Value {
	switch fd.Kind() {
	case protoreflect.StringKind:
		return protoreflect.ValueOfString(fmt.Sprintf("%s-%d", fd.Name(), k))
	case protoreflect.BoolKind:
		return protoreflect.ValueOfBool(true)
	case protoreflect.Int32Kind:
		return protoreflect.ValueOfInt32(int32(-7 - k))
	case protoreflect.Int64Kind:
		return protoreflect.ValueOfInt64(int64(1)<<60 + int64(k))
	case protoreflect.DoubleKind:
		return protoreflect.ValueOfFloat64(1e-7 + float64(k)*1.5e21)
	}
	panic(fmt.Sprintf("%s: kind %s", fd.FullName(), fd.Kind()))
}
