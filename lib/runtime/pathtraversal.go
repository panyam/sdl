package runtime

import (
	"fmt"
	"sync"

	"strings"

	"github.com/panyam/sdl/lib/ir"
)

// PathTraversal performs breadth-first traversal to discover all possible execution paths
//
// Current limitations:
//   - Control flow dependencies are not properly represented. All method calls within
//     a method are shown as sibling edges rather than showing sequential/conditional
//     relationships. For example, if a method calls A, then conditionally calls B or C,
//     this will show A, B, and C as three sibling edges rather than A followed by
//     a choice between B and C.
type PathTraversal struct {
	program *ir.Program
	mu      sync.Mutex
	visited map[string]bool // Track visited (component.method) to prevent cycles
	edgeID  int64           // Counter for unique edge IDs
}

// AllPathsTraceData represents the complete execution tree (matches proto structure)
type AllPathsTraceData struct {
	TraceID string    `json:"trace_id"`
	Root    TraceNode `json:"root"`
}

// TraceNode represents a single node in the execution tree (matches proto structure)
type TraceNode struct {
	StartingTarget string      `json:"starting_target"`
	Edges          []Edge      `json:"edges"`
	Groups         []GroupInfo `json:"groups"`
}

// Edge represents a transition from one node to another (matches proto structure)
type Edge struct {
	ID            string    `json:"id"`
	NextNode      TraceNode `json:"next_node"`
	Label         string    `json:"label"`
	IsAsync       bool      `json:"is_async"`
	IsReverse     bool      `json:"is_reverse"`
	Probability   string    `json:"probability"`
	Condition     string    `json:"condition"`
	IsConditional bool      `json:"is_conditional"`
}

// GroupInfo allows flexible grouping of edges with labels (matches proto structure)
type GroupInfo struct {
	GroupStart int32  `json:"group_start"`
	GroupEnd   int32  `json:"group_end"`
	GroupLabel string `json:"group_label"`
	GroupType  string `json:"group_type"`
}

// NewPathTraversal creates a new path traversal engine
// NewPathTraversal creates a traversal over program's components.
func NewPathTraversal(program *ir.Program) *PathTraversal {
	return &PathTraversal{
		program: program,
		visited: make(map[string]bool),
		edgeID:  1,
	}
}

// TraceAllPaths performs breadth-first traversal starting from the given component.method
func (pt *PathTraversal) TraceAllPaths(currentCompName string, comp *ir.Component, methodName string, maxDepth int32) (*AllPathsTraceData, error) {
	// Check method exists
	m := comp.Method(methodName)
	if m == nil {
		return nil, fmt.Errorf("method '%s' not found in component '%s ( %s )'", methodName, currentCompName, comp.Name)
	}

	// Reset state for new traversal
	pt.mu.Lock()
	pt.visited = make(map[string]bool)
	pt.edgeID = 1
	pt.mu.Unlock()

	// Build the root node by traversing all paths (here we use the type name instead of the attribute name)
	rootTarget := fmt.Sprintf("%s.%s", comp.Name, methodName)
	rootNode, err := pt.buildTraceNode(currentCompName, comp, m, maxDepth, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to build trace tree: %w", err)
	}

	return &AllPathsTraceData{
		TraceID: fmt.Sprintf("%s_allpaths_%d", rootTarget, pt.edgeID),
		Root:    *rootNode,
	}, nil
}

// buildTraceNode recursively builds a trace node by analyzing the method body
func (pt *PathTraversal) buildTraceNode(currentCompName string, comp *ir.Component, m *ir.Method, maxDepth int32, currentDepth int32) (*TraceNode, error) {
	target := fmt.Sprintf("%s.%s", comp.Name, m.Name)
	if maxDepth > 0 && currentDepth >= maxDepth {
		return &TraceNode{
			StartingTarget: target,
			Edges:          []Edge{},
			Groups:         []GroupInfo{},
		}, nil
	}

	// Check for cycles - if we've already visited this target, don't recurse
	pt.mu.Lock()
	if pt.visited[target] {
		pt.mu.Unlock()
		return &TraceNode{
			StartingTarget: target,
			Edges:          []Edge{},
			Groups:         []GroupInfo{{GroupLabel: "cycle detected", GroupType: "cycle"}},
		}, nil
	}
	pt.visited[target] = true
	pt.mu.Unlock()

	node := &TraceNode{
		StartingTarget: target,
		Edges:          []Edge{},
		Groups:         []GroupInfo{},
	}

	// Analyze the method body to find all possible call paths
	if m.Body != nil {
		edges, groups, err := pt.analyzeStatement(currentCompName, comp, m.Body, maxDepth, currentDepth+1)
		if err != nil {
			return nil, err
		}
		node.Edges = edges
		node.Groups = groups
	}

	// Mark as no longer being processed (allow revisiting in different call stacks)
	pt.mu.Lock()
	delete(pt.visited, target)
	pt.mu.Unlock()

	return node, nil
}

// analyzeStatement analyzes a statement and returns edges and groups. It
// panics on a statement kind it doesn't handle.
func (pt *PathTraversal) analyzeStatement(currentCompName string, currentComp *ir.Component, stmt ir.Stmt, maxDepth int32, currentDepth int32) ([]Edge, []GroupInfo, error) {
	var edges []Edge
	var groups []GroupInfo

	switch s := stmt.(type) {
	case *ir.Block:
		for _, childStmt := range s.Stmts {
			childEdges, childGroups, err := pt.analyzeStatement(currentCompName, currentComp, childStmt, maxDepth, currentDepth)
			if err != nil {
				return nil, nil, err
			}
			edges = append(edges, childEdges...)
			groups = append(groups, childGroups...)
		}

	case *ir.ExprStmt:
		if exprEdges, err := pt.analyzeExpression(currentCompName, currentComp, s.X, maxDepth, currentDepth); err == nil {
			edges = append(edges, exprEdges...)
		}

	case *ir.If:
		// The condition always runs, so its calls are unconditional edges.
		condEdges, err := pt.analyzeExpression(currentCompName, currentComp, s.Cond, maxDepth, currentDepth)
		if err != nil {
			return nil, nil, err
		}
		edges = append(edges, condEdges...)

		// Analyze both branches of the if statement
		conditionStr := pt.expressionToString(s.Cond)
		groupStart := int32(len(edges))

		if s.Then != nil {
			thenEdges, thenGroups, err := pt.analyzeStatement(currentCompName, currentComp, s.Then, maxDepth, currentDepth)
			if err != nil {
				return nil, nil, err
			}
			for i := range thenEdges {
				thenEdges[i].IsConditional = true
				thenEdges[i].Condition = conditionStr
			}
			edges = append(edges, thenEdges...)
			groups = append(groups, thenGroups...)
		}

		if s.Else != nil {
			elseEdges, elseGroups, err := pt.analyzeStatement(currentCompName, currentComp, s.Else, maxDepth, currentDepth)
			if err != nil {
				return nil, nil, err
			}
			negCondition := fmt.Sprintf("!(%s)", conditionStr)
			for i := range elseEdges {
				elseEdges[i].IsConditional = true
				elseEdges[i].Condition = negCondition
			}
			edges = append(edges, elseEdges...)
			groups = append(groups, elseGroups...)
		}

		// Add group for the entire if statement
		if len(edges) > int(groupStart) {
			groups = append(groups, GroupInfo{
				GroupStart: groupStart,
				GroupEnd:   int32(len(edges) - 1),
				GroupLabel: fmt.Sprintf("if %s", conditionStr),
				GroupType:  "conditional",
			})
		}

	case *ir.For:
		if s.Cond != nil {
			condEdges, err := pt.analyzeExpression(currentCompName, currentComp, s.Cond, maxDepth, currentDepth)
			if err != nil {
				return nil, nil, err
			}
			edges = append(edges, condEdges...)
		}
		groupStart := int32(len(edges))
		if s.Body != nil {
			bodyEdges, bodyGroups, err := pt.analyzeStatement(currentCompName, currentComp, s.Body, maxDepth, currentDepth)
			if err != nil {
				return nil, nil, err
			}
			edges = append(edges, bodyEdges...)
			groups = append(groups, bodyGroups...)
		}

		if len(edges) > int(groupStart) {
			loopCondition := "unknown loop"
			if s.Cond != nil {
				loopCondition = pt.expressionToString(s.Cond)
			}
			groups = append(groups, GroupInfo{
				GroupStart: groupStart,
				GroupEnd:   int32(len(edges) - 1),
				GroupLabel: fmt.Sprintf("for %s", loopCondition),
				GroupType:  "loop",
			})
		}

	case *ir.Return:
		if s.Value != nil {
			returnEdges, err := pt.analyzeExpression(currentCompName, currentComp, s.Value, maxDepth, currentDepth)
			if err != nil {
				return nil, nil, err
			}
			edges = append(edges, returnEdges...)
		}

	case *ir.Let:
		letEdges, err := pt.analyzeExpression(currentCompName, currentComp, s.Value, maxDepth, currentDepth)
		if err != nil {
			return nil, nil, err
		}
		edges = append(edges, letEdges...)

	case *ir.Assign:
		rightEdges, _ := pt.analyzeExpression(currentCompName, currentComp, s.Value, maxDepth, currentDepth)
		edges = append(edges, rightEdges...)

	case *ir.Delay:
		durEdges, err := pt.analyzeExpression(currentCompName, currentComp, s.Duration, maxDepth, currentDepth)
		if err != nil {
			return nil, nil, err
		}
		edges = append(edges, durEdges...)

	case *ir.Switch:
		xEdges, err := pt.analyzeExpression(currentCompName, currentComp, s.X, maxDepth, currentDepth)
		if err != nil {
			return nil, nil, err
		}
		edges = append(edges, xEdges...)
		for _, c := range s.Cases {
			condEdges, err := pt.analyzeExpression(currentCompName, currentComp, c.Cond, maxDepth, currentDepth)
			if err != nil {
				return nil, nil, err
			}
			bodyEdges, bodyGroups, err := pt.analyzeStatement(currentCompName, currentComp, c.Body, maxDepth, currentDepth)
			if err != nil {
				return nil, nil, err
			}
			edges = append(append(edges, condEdges...), bodyEdges...)
			groups = append(groups, bodyGroups...)
		}
		if s.Default != nil {
			defEdges, defGroups, err := pt.analyzeStatement(currentCompName, currentComp, s.Default, maxDepth, currentDepth)
			if err != nil {
				return nil, nil, err
			}
			edges = append(edges, defEdges...)
			groups = append(groups, defGroups...)
		}

	default:
		return nil, nil, fmt.Errorf("path traversal can't analyze statement %T", s)
	}

	return edges, groups, nil
}

// analyzeExpression returns the edges for the calls in expr, in source
// order. A call's receiver and arguments come before the call's own edge.
// Reads and constants have no calls. Edges inside a go body are marked
// IsAsync. An expression kind it can't analyze is an error.
func (pt *PathTraversal) analyzeExpression(currentCompName string, currentComp *ir.Component, expr ir.Expr, maxDepth int32, currentDepth int32) ([]Edge, error) {
	var edges []Edge
	walk := func(es ...ir.Expr) error {
		for _, e := range es {
			if e == nil {
				continue
			}
			sub, err := pt.analyzeExpression(currentCompName, currentComp, e, maxDepth, currentDepth)
			if err != nil {
				return err
			}
			edges = append(edges, sub...)
		}
		return nil
	}

	var err error
	switch e := expr.(type) {
	case *ir.Call:
		if err = walk(e.Recv); err == nil {
			err = walk(e.Args...)
		}
		if err == nil {
			edge, callErr := pt.createEdgeFromCall(currentCompName, currentComp, e, maxDepth, currentDepth)
			if callErr == nil && edge != nil {
				edges = append(edges, *edge)
			}
		}

	case *ir.Binary:
		err = walk(e.Left, e.Right)

	case *ir.Unary:
		err = walk(e.X)

	case *ir.Range:
		err = walk(append([]ir.Expr{e.Low, e.Mode, e.High}, e.Args...)...)

	case *ir.Sample:
		err = walk(e.From)

	case *ir.Dist:
		err = walk(e.Total)
		for _, c := range e.Cases {
			if err == nil {
				err = walk(c.Weight, c.Body)
			}
		}
		if err == nil {
			err = walk(e.Default)
		}

	case *ir.Tuple:
		err = walk(e.Elems...)

	case *ir.Index:
		err = walk(e.Recv, e.Key)

	case *ir.Len:
		err = walk(e.X)

	case *ir.Wait:
		err = walk(e.Futures...)
		for _, a := range e.Args {
			if err == nil {
				err = walk(a.Value)
			}
		}

	case *ir.Go:
		if err = walk(e.Loop); err != nil {
			break
		}
		var body []Edge
		switch b := e.Body.(type) {
		case ir.Expr:
			body, err = pt.analyzeExpression(currentCompName, currentComp, b, maxDepth, currentDepth)
		case ir.Stmt:
			body, _, err = pt.analyzeStatement(currentCompName, currentComp, b, maxDepth, currentDepth)
		}
		for i := range body {
			body[i].IsAsync = true
		}
		edges = append(edges, body...)

	case *ir.LocalRef, *ir.SelfRef, *ir.FieldRef, *ir.Const, *ir.EnumConst:
		// Reads and constants have no calls in them

	default:
		err = fmt.Errorf("path traversal can't analyze expression %T", e)
	}
	if err != nil {
		return nil, err
	}
	return edges, nil
}

// createEdgeFromCall creates an edge from a method call expression
func (pt *PathTraversal) createEdgeFromCall(currentCompName string, currentComp *ir.Component, call *ir.Call, maxDepth int32, currentDepth int32) (*Edge, error) {
	receiverName, methodName, err := pt.extractCallTarget(call)
	if err != nil {
		return nil, err
	}

	var targetCompName string
	var targetComp *ir.Component
	var targetMethod *ir.Method

	if receiverName == "self" {
		targetCompName = currentCompName
		targetComp = currentComp
		targetMethod = targetComp.Method(methodName)
	} else if info := localComponent(call.Recv); info != nil {
		// A local holding an item of a List of components (#224).
		targetCompName = receiverName
		targetComp, _ = pt.program.Component(info.Component)
		if targetComp != nil {
			targetMethod = targetComp.Method(methodName)
		}
	} else if receiverName != "" {
		// Call to a dependency - find the component type from the uses fields
		if f := currentComp.Field(receiverName); f != nil && f.Kind == ir.FieldUses {
			targetCompName = f.Name
			targetComp, _ = pt.program.Component(f.Component)
			if targetComp == nil {
				panic("Shouldnt be here. Components should have been resolved")
			}
			targetMethod = targetComp.Method(methodName)
		}
	} else {
		// Direct function call (e.g., delay()) - skip these as they're not component calls
		return nil, nil
	}

	// If we couldn't find the component or method, create a simple edge
	if targetComp == nil || targetMethod == nil {
		return &Edge{
			ID:    pt.nextEdgeID(),
			Label: "calls",
			NextNode: TraceNode{
				StartingTarget: fmt.Sprintf("%s.%s", receiverName, methodName),
				Edges:          []Edge{},
				Groups:         []GroupInfo{},
			},
		}, nil
	}

	nextNode, err := pt.buildTraceNode(targetCompName, targetComp, targetMethod, maxDepth, currentDepth)
	if err != nil {
		return nil, err
	}

	return &Edge{
		ID:       pt.nextEdgeID(),
		Label:    "calls",
		NextNode: *nextNode,
	}, nil
}

// extractCallTarget names a call's receiver and method. A call written
// `self.m()` gives "self"; `self.dep.m()`, `dep.m()` and `local.m()` give the
// field or local's name; a bare `m()` or a file-level function gives "".
// Any longer receiver chain is an error, and the call is skipped.
// localComponent returns the component type of a local receiver, such as
// the d of `for d in self.disks`, or nil for any other receiver.
func localComponent(recv ir.Expr) *ir.ComponentTypeInfo {
	l, ok := recv.(*ir.LocalRef)
	if !ok || l.Local.Type == nil {
		return nil
	}
	info, _ := l.Local.Type.Info.(*ir.ComponentTypeInfo)
	return info
}

func (pt *PathTraversal) extractCallTarget(call *ir.Call) (string, string, error) {
	methodName := call.Method.Name
	if i := strings.LastIndex(methodName, "."); i >= 0 {
		methodName = methodName[i+1:]
	}
	switch r := call.Recv.(type) {
	case nil:
		return "", methodName, nil
	case *ir.SelfRef:
		if r.Implicit {
			return "", methodName, nil
		}
		return "self", methodName, nil
	case *ir.FieldRef:
		if _, ok := r.Recv.(*ir.SelfRef); ok {
			return r.Name, methodName, nil
		}
	case *ir.LocalRef:
		return r.Local.Name, methodName, nil
	}
	return "", "", fmt.Errorf("unable to extract call target from expression")
}

// expressionToString prints a condition the way it was written, for names,
// fields, enum constants and binary operators, and "unknown" for anything else.
func (pt *PathTraversal) expressionToString(expr ir.Expr) string {
	if expr == nil {
		return "nil"
	}

	switch e := expr.(type) {
	case *ir.LocalRef:
		return e.Local.Name
	case *ir.SelfRef:
		return "self"
	case *ir.FieldRef:
		if self, ok := e.Recv.(*ir.SelfRef); ok && self.Implicit {
			return e.Name
		}
		return fmt.Sprintf("%s.%s", pt.expressionToString(e.Recv), e.Name)
	case *ir.EnumConst:
		return fmt.Sprintf("%s.%s", e.Enum.Name, e.Variant)
	case *ir.Binary:
		left := pt.expressionToString(e.Left)
		right := pt.expressionToString(e.Right)
		return fmt.Sprintf("%s %s %s", left, e.Op, right)
	default:
		return "unknown"
	}
}

// nextEdgeID generates the next unique edge ID
func (pt *PathTraversal) nextEdgeID() string {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	id := fmt.Sprintf("edge_%d", pt.edgeID)
	pt.edgeID++
	return id
}
