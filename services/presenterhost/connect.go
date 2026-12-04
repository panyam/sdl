package presenterhost

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/panyam/goapplib/wasmhost"
	"github.com/panyam/sdl/services"
)

// The worker answers the Connect protocol itself, so it links neither
// connect-go nor net/http (#127). It covers what the page's connect-web client
// sends: unary calls and server streams in JSON, without compression. The
// messages are the plain structs, whose JSON matches protojson's, so the
// worker links no protobuf runtime either (#140). Binary proto gets 415. https://connectrpc.com/docs/protocol/ is the spec.

// route answers one procedure. contentType is the request's media type with
// any parameters dropped.
type route func(ctx context.Context, w wasmhost.ResponseWriter, contentType string, body []byte)

// connectHandler serves routes under prefix, such as "/sdl.v1.WorkspacePresenter/".
type connectHandler struct {
	prefix string
	routes map[string]route
}

func (c *connectHandler) ServeWasm(ctx context.Context, w wasmhost.ResponseWriter, req *wasmhost.Request) {
	contentType, _, _ := strings.Cut(req.Header.Get("content-type"), ";")
	contentType = strings.TrimSpace(contentType)
	name, ok := strings.CutPrefix(req.Path(), c.prefix)
	r := c.routes[name]
	switch {
	case !ok || r == nil:
		writeUnaryError(w, "unimplemented", fmt.Sprintf("%s is not a procedure", req.Path()))
	case req.Method != "POST":
		writeUnaryError(w, "unimplemented", fmt.Sprintf("%s: only POST is supported", req.Method))
	case compressed(req.Header):
		writeUnaryError(w, "unimplemented", "compressed requests are not supported")
	default:
		r(ctx, w, contentType, req.Body)
	}
}

func compressed(h wasmhost.Header) bool {
	for _, k := range []string{"content-encoding", "connect-content-encoding"} {
		if v := h.Get(k); v != "" && v != "identity" {
			return true
		}
	}
	return false
}

// unary answers a unary call, which carries "application/json".
func unary[Req, Res any](call func(context.Context, *Req) (*Res, error)) route {
	return func(ctx context.Context, w wasmhost.ResponseWriter, contentType string, body []byte) {
		if contentType != "application/json" {
			unsupported(w, "application/json")
			return
		}
		req := new(Req)
		if err := json.Unmarshal(body, req); err != nil {
			writeUnaryError(w, "invalid_argument", err.Error())
			return
		}
		res, err := call(ctx, req)
		if err != nil {
			writeUnaryError(w, errorCode(err), err.Error())
			return
		}
		out, err := json.Marshal(res)
		if err != nil {
			writeUnaryError(w, "internal", err.Error())
			return
		}
		w.Header().Set("content-type", contentType)
		w.WriteHeader(200)
		w.Write(out)
	}
}

// serverStream answers a server-streaming call, which carries
// "application/connect+json". Its request and each message it sends are
// frames: a flags byte, a big-endian length and the message. A last frame
// with flag endStream carries the outcome.
func serverStream[Req, Res any](call func(context.Context, *Req, func(*Res) error) error) route {
	return func(ctx context.Context, w wasmhost.ResponseWriter, contentType string, body []byte) {
		if contentType != "application/connect+json" {
			unsupported(w, "application/connect+json")
			return
		}
		w.Header().Set("content-type", contentType)
		w.WriteHeader(200)

		req := new(Req)
		err := readFrame(body, func(msg []byte) error { return json.Unmarshal(msg, req) })
		if err == nil {
			err = call(ctx, req, func(m *Res) error {
				out, err := json.Marshal(m)
				if err != nil {
					return err
				}
				writeFrame(w, 0, out)
				w.Flush()
				return nil
			})
		}
		writeEndStream(w, err)
	}
}

const endStream = 0x02

func readFrame(body []byte, read func([]byte) error) error {
	if len(body) < 5 {
		return codeError{"invalid_argument", errors.New("request is not a frame")}
	}
	n := binary.BigEndian.Uint32(body[1:5])
	if body[0] != 0 || uint32(len(body)-5) != n {
		return codeError{"invalid_argument", errors.New("request must be one uncompressed frame")}
	}
	if err := read(body[5:]); err != nil {
		return codeError{"invalid_argument", err}
	}
	return nil
}

func writeFrame(w wasmhost.ResponseWriter, flags byte, msg []byte) {
	var head [5]byte
	head[0] = flags
	binary.BigEndian.PutUint32(head[1:], uint32(len(msg)))
	w.Write(head[:])
	w.Write(msg)
}

type wireError struct {
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

// codeError carries a code the handler chose itself, such as for a malformed
// frame, past services.ErrorCode.
type codeError struct {
	code string
	err  error
}

func (e codeError) Error() string { return e.err.Error() }

func errorCode(err error) string {
	if ce, ok := err.(codeError); ok {
		return ce.code
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline_exceeded"
	}
	return services.ErrorCode(err)
}

func writeEndStream(w wasmhost.ResponseWriter, err error) {
	var end struct {
		Error *wireError `json:"error,omitempty"`
	}
	if err != nil {
		end.Error = &wireError{Code: errorCode(err), Message: err.Error()}
	}
	out, _ := json.Marshal(end)
	writeFrame(w, endStream, out)
}

// unsupported answers a request in an encoding the worker doesn't speak, such
// as binary proto, with 415 and the one it does, as the spec asks.
func unsupported(w wasmhost.ResponseWriter, accept string) {
	w.Header().Set("accept-post", accept)
	w.WriteHeader(415)
}

func writeUnaryError(w wasmhost.ResponseWriter, code, message string) {
	out, _ := json.Marshal(wireError{Code: code, Message: message})
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(httpStatus[code])
	w.Write(out)
}

// httpStatus is the status Connect gives each code on a unary error.
var httpStatus = map[string]int{
	"canceled":            499,
	"unknown":             500,
	"invalid_argument":    400,
	"deadline_exceeded":   504,
	"not_found":           404,
	"already_exists":      409,
	"permission_denied":   403,
	"resource_exhausted":  429,
	"failed_precondition": 400,
	"aborted":             409,
	"out_of_range":        400,
	"unimplemented":       501,
	"internal":            500,
	"unavailable":         503,
	"data_loss":           500,
	"unauthenticated":     401,
}
