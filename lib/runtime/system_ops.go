package runtime

import (
	"github.com/panyam/sdl/lib/ir"
	"sort"
	"strings"

	"github.com/panyam/sdl/lib/components"
)

// TraceAllPaths performs BFS path discovery from a component method in the system.
func TraceAllPaths(sys *SystemInstance, componentName, methodName string, maxDepth int) (*AllPathsTraceData, error) {
	compInst := sys.FindComponent(componentName)
	if compInst == nil {
		return nil, nil
	}

	pt := NewPathTraversal(sys.File.Program)
	return pt.TraceAllPaths(componentName, compInst.Component, methodName, int32(maxDepth))
}

// ComponentUtilization holds utilization info for a single component.
type ComponentUtilization struct {
	Component string
	Infos     []components.UtilizationInfo
}

// GetSystemUtilization returns one entry per native resource in the system,
// with Component set to the resource's dotted path (e.g. "arch.database.pool").
// A shared instance reached by several paths is reported once, under its
// shortest path. Exactly one resource, the most utilized, is marked as the
// bottleneck.
func GetSystemUtilization(sys *SystemInstance) []*ComponentUtilization {
	if sys == nil || sys.Env == nil {
		return nil
	}

	var owned []ownedUtilization
	for varName, value := range sys.Env.All() {
		if varName == "self" {
			continue
		}
		if compInst, ok := value.Value.(*ComponentInstance); ok {
			compInst.collectUtilization(varName, &owned)
		}
	}

	type key struct {
		owner    *ComponentInstance
		resource string
	}
	best := map[key]int{}
	for i, o := range owned {
		k := key{o.Owner, o.Info.ResourceName}
		j, seen := best[k]
		if !seen || shorterPath(o.Info.ComponentPath, owned[j].Info.ComponentPath) {
			best[k] = i
		}
	}

	infos := make([]components.UtilizationInfo, 0, len(best))
	for _, i := range best {
		info := owned[i].Info
		info.IsBottleneck = false
		infos = append(infos, info)
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].ComponentPath < infos[j].ComponentPath })
	components.GetBottleneckUtilization(infos)

	results := make([]*ComponentUtilization, len(infos))
	for i, info := range infos {
		path := info.ComponentPath
		info.ComponentPath = ""
		results[i] = &ComponentUtilization{Component: path, Infos: []components.UtilizationInfo{info}}
	}
	return results
}

func shorterPath(a, b string) bool {
	da, db := strings.Count(a, "."), strings.Count(b, ".")
	if da != db {
		return da < db
	}
	return a < b
}

// ComponentPaths maps every component instance in the system to its dotted
// path from the system (e.g. "arch.database"). A shared instance reached by
// several paths gets its shortest one, as in GetSystemUtilization.
func (s *SystemInstance) ComponentPaths() map[*ComponentInstance]string {
	out := map[*ComponentInstance]string{}
	if s == nil || s.Env == nil {
		return out
	}
	var walk func(ci *ComponentInstance, path string)
	walk = func(ci *ComponentInstance, path string) {
		if prev, seen := out[ci]; seen && !shorterPath(path, prev) {
			return
		}
		out[ci] = path
		if ci.IsNative {
			return
		}
		for _, dep := range ci.Component.Fields {
			if dep.Kind != ir.FieldUses {
				continue
			}
			binding, ok := ci.Env.Get(dep.Name)
			if !ok {
				continue
			}
			if child, ok := binding.Value.(*ComponentInstance); ok && child != nil {
				walk(child, path+"."+dep.Name)
			}
		}
	}
	for varName, value := range s.Env.All() {
		if varName == "self" {
			continue
		}
		if ci, ok := value.Value.(*ComponentInstance); ok && ci != nil {
			walk(ci, varName)
		}
	}
	return out
}
