package decl

import (
	"fmt"
	"os"
	"path/filepath"
)

// SourceError is an error at a position in an SDL file, from the parser or
// from inference. It prints as `path:line:col: message`, the form compilers
// and editors use, with path relative to the working directory when it can
// be (#194). File is empty until the loader knows which file the error is
// in, and then the error prints as `line:col: message`.
type SourceError struct {
	File string
	Pos  Location
	Msg  string
}

func (e *SourceError) Error() string {
	if e.File == "" {
		return fmt.Sprintf("%d:%d: %s", e.Pos.Line, e.Pos.Col, e.Msg)
	}
	return fmt.Sprintf("%s:%d:%d: %s", DisplayPath(e.File), e.Pos.Line, e.Pos.Col, e.Msg)
}

// DisplayPath gives path relative to the working directory, or path itself
// when no relative path exists.
func DisplayPath(path string) string {
	wd, err := os.Getwd()
	if err != nil || !filepath.IsAbs(path) {
		return path
	}
	if rel, err := filepath.Rel(wd, path); err == nil {
		return rel
	}
	return path
}
