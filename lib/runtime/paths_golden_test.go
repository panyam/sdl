package runtime

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestPathGoldens pins TraceAllPaths from every generator target of every
// example. It had no test when #116 moved it to ir. A traversal that panics
// is recorded as a panic, without its message.
func TestPathGoldens(t *testing.T) {
	defer QuietTest(t)()
	for _, ex := range exampleFiles(t) {
		fi, names := loadExample(t, ex.file)
		if len(names) == 0 {
			continue
		}
		var b strings.Builder
		for _, sysName := range names {
			sys := newExampleSystem(t, fi, sysName)
			fmt.Fprintf(&b, "system %s\n", sysName)
			for _, gen := range sys.Generators {
				writePaths(&b, sys, gen.Component, gen.Method)
			}
		}
		t.Run(ex.name, func(t *testing.T) {
			checkGolden(t, filepath.Join("testdata", "golden", "paths", ex.name+".paths"), b.String())
		})
	}
}

// TestFlowShapes pins the flow rates and paths for testdata/flows/shapes.sdl,
// which has one method per call shape the two analyses tell apart.
func TestFlowShapes(t *testing.T) {
	defer QuietTest(t)()
	fi, names := loadExample(t, "testdata/flows/shapes.sdl")
	var b strings.Builder
	for _, sysName := range names {
		sys := newExampleSystem(t, fi, sysName)
		writeFlowRates(&b, sys, generatorConfigs(sys))
		for _, gen := range sys.Generators {
			writePaths(&b, sys, gen.Component, gen.Method)
		}
	}
	checkGolden(t, filepath.Join("testdata", "golden", "flow_shapes.trace"), b.String())
}

func writePaths(b *strings.Builder, sys *SystemInstance, component, method string) {
	fmt.Fprintf(b, "\npaths %s.%s\n", component, method)
	data, err := tracePathsRecovering(sys, component, method)
	switch {
	case err != nil:
		fmt.Fprintf(b, "error %v\n", err)
	case data == nil:
		b.WriteString("none\n")
	default:
		writeTraceNode(b, &data.Root, "  ")
	}
}

func tracePathsRecovering(sys *SystemInstance, component, method string) (data *AllPathsTraceData, err error) {
	defer func() {
		if r := recover(); r != nil {
			data, err = nil, fmt.Errorf("panic")
		}
	}()
	return TraceAllPaths(sys, component, method, 10)
}

func writeTraceNode(b *strings.Builder, n *TraceNode, indent string) {
	fmt.Fprintf(b, "%s%s\n", indent, n.StartingTarget)
	for _, g := range n.Groups {
		fmt.Fprintf(b, "%s  group %d-%d %s %q\n", indent, g.GroupStart, g.GroupEnd, g.GroupType, g.GroupLabel)
	}
	for _, e := range n.Edges {
		fmt.Fprintf(b, "%s  edge %s %s", indent, e.ID, e.Label)
		if e.IsConditional {
			fmt.Fprintf(b, " if %q", e.Condition)
		}
		if e.IsAsync {
			b.WriteString(" async")
		}
		b.WriteString("\n")
		writeTraceNode(b, &e.NextNode, indent+"    ")
	}
}
