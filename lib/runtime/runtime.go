package runtime

import (
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"sync/atomic"

	cd "github.com/panyam/sdl/lib/components/decl"
	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

type NativeMethod func(eval *SimpleEval, currTime *core.Duration, args ...Value) (result Value, returned bool)

// FileSource loads the SDL file at path with everything it imports, and
// returns the program its systems link to and the canonical path of path's
// own module in it. loader.FileSource is the usual implementation.
type FileSource func(path string) (program *ir.Program, root string, err error)

type Runtime struct {
	files          FileSource
	NativeObjects  []any
	fileInstances  map[string]*FileInstance
	nativeMethods  map[string]NativeMethod
	nativeAggrs    map[string]Aggregator
	nativeComps    map[string]any
	nativeCompCons map[string]func(name string) any

	// generation counts the param and arrival-rate changes made to this
	// runtime's instances. A native's outcomes depend on its params and
	// arrival rates, and a gobatch summary depends on those and on SDL params,
	// so any change here rebuilds both on their next use
	// (ComponentInstance.invokeNative, batchSummaryFor).
	generation atomic.Uint64
}

// NewRuntime returns a runtime that reads SDL files from files.
func NewRuntime(files FileSource) (r *Runtime) {
	r = &Runtime{
		files:         files,
		fileInstances: make(map[string]*FileInstance),
		nativeMethods: make(map[string]NativeMethod),
	}
	r.RegisterNativeMethod("log", Native_log)
	r.RegisterNativeMethod("delay", Native_delay)
	return
}

func (r *Runtime) RegisterNativeMethod(name string, f NativeMethod) {
	r.nativeMethods[name] = f
}

// LoadFile loads filePath through the runtime's FileSource, and returns its
// FileInstance. It asks the FileSource every time, so an edited file loads
// its new program. When the program is the one the file already has, it
// returns the same FileInstance (#135).
func (r *Runtime) LoadFile(filePath string) (*FileInstance, error) {
	program, root, err := r.files(filePath)
	if err != nil {
		return nil, err
	}
	if inst := r.fileInstances[root]; inst != nil && inst.Program == program {
		return inst, nil
	}
	out := &FileInstance{Runtime: r, Program: program, Module: program.Module(root)}
	r.fileInstances[root] = out
	return out, nil
}

// Refresh asks the FileSource again for every loaded file except the one at
// canonical path except, usually the file just loaded. A file whose program
// is unchanged keeps its FileInstance. A file with a new program, such as
// one that imports a file that changed, gets a new FileInstance, and changed
// lists those in path order. A file that no longer loads is dropped, so its
// systems are no longer available, and failed holds its error by canonical
// path (#181).
func (r *Runtime) Refresh(except string) (changed []*FileInstance, failed map[string]error) {
	for _, root := range slices.Sorted(maps.Keys(r.fileInstances)) {
		if root == except {
			continue
		}
		inst := r.fileInstances[root]
		program, _, err := r.files(root)
		if err != nil {
			delete(r.fileInstances, root)
			if failed == nil {
				failed = map[string]error{}
			}
			failed[root] = err
			continue
		}
		if program == inst.Program {
			continue
		}
		out := &FileInstance{Runtime: r, Program: program, Module: program.Module(root)}
		r.fileInstances[root] = out
		changed = append(changed, out)
	}
	return changed, failed
}

// Gets the value of a parameter given by a path "comp1.comp2...compN.ParamName" starting at a given System
// and returns its Value
func (r *Runtime) GetParam(system *SystemInstance, paramPath string) (value value.Value, err error) {
	// 1. resolve comp1.comp2.compN...ParamName to a nested component
	// 2. Get the ParamName at compN (look up the component instance's env)
	// 3. Return the value (if any)

	parts := strings.Split(paramPath, ".")
	if len(parts) < 2 {
		return value, fmt.Errorf("invalid parameter path: %s", paramPath)
	}

	// Extract parameter name (last part)
	paramName := parts[len(parts)-1]
	componentPath := strings.Join(parts[:len(parts)-1], ".")

	// Find the component instance using FindComponent
	componentInstance := system.FindComponent(componentPath)
	if componentInstance == nil {
		return value, fmt.Errorf("component '%s' not found", componentPath)
	}

	// Get the parameter value from the component's environment
	paramValue, ok := componentInstance.Get(paramName)
	if !ok {
		return value, fmt.Errorf("parameter '%s' not found in component '%s'", paramName, componentPath)
	}
	return paramValue, nil
}

func (r *Runtime) BatchSetParams(system *SystemInstance, paramPaths []string, newValues []value.Value, oldValues map[string]value.Value) (err error) {
	// 1. resolve comp1.comp2.compN...ParamName to a nested component
	// 2. Get the ParamName at compN (look up the component instance's env)
	// 3. Set ParamName on compN
	// 4. Return oldValue and error (if any)

	for i, paramPath := range paramPaths {
		parts := strings.Split(paramPath, ".")
		if len(parts) < 2 {
			err = fmt.Errorf("invalid parameter path: %s", paramPath)
			return
		}
		newValue := newValues[i]

		// Extract parameter name (last part)
		paramName := parts[len(parts)-1]
		componentPath := strings.Join(parts[:len(parts)-1], ".")

		// Find the component instance using FindComponent
		componentInstance := system.FindComponent(componentPath)
		if componentInstance == nil {
			err = fmt.Errorf("component '%s' not found", componentPath)
			return
		}

		oldValue, _ := componentInstance.Get(paramName)
		oldValues[paramPath] = oldValue
		err = componentInstance.Set(paramName, newValue)
	}
	return
}

// Sets the value of a parameter given by a path "comp1.comp2...compN.ParamName" starting at a given System
// and sets its new value.  Returns the oldValue (whether success or failure) and returns an error
// if setting failed
func (r *Runtime) SetParam(system *SystemInstance, paramPath string, newValue value.Value) (oldValue value.Value, err error) {
	oldValues := map[string]value.Value{}
	err = r.BatchSetParams(system, []string{paramPath}, []value.Value{newValue}, oldValues)
	if err != nil {
		return value.Nil, err
	}
	return oldValues[paramPath], err
}

// AvailableSystems returns every system the loaded files declare, by name.
func (r *Runtime) AvailableSystems() (out map[string]*ir.System) {
	out = make(map[string]*ir.System)
	for _, finst := range r.fileInstances {
		for _, sys := range finst.Module.Systems {
			out[sys.Name] = sys
		}
	}
	return out
}

// Looks up all the files for the system maching the given name and initializes it
func (r *Runtime) NewSystem(systemName string) (sysInst *SystemInstance, err error) {
	log.Println("File Instances: ", r.fileInstances)
	for _, finst := range r.fileInstances {
		if finst.system(systemName) == nil {
			continue
		}
		sysInst, _, err = finst.NewSystem(systemName, true)
		if err != nil {
			return nil, err
		}
		if sysInst != nil {
			return sysInst, nil
		}
	}
	return nil, fmt.Errorf("system '%s' not found in any loaded file", systemName)
}

func (r *Runtime) CreateNativeComponent(name string) NativeObject {
	switch name {
	case "Disk", "NativeDisk":
		return cd.NewDisk(name)
	case "DiskWithContention":
		return cd.NewDiskWithContention() // Default to SSD
	case "HashIndex":
		return cd.NewHashIndex(name)
	case "BTreeIndex":
		return cd.NewBTreeIndex(name)
	case "BitmapIndex":
		return cd.NewBitmapIndex(name)
	case "Cache":
		return cd.NewCacheWithContention(name)
	case "LSMTree":
		return cd.NewLSMTree(name)
	case "MM1Queue":
		return cd.NewMM1Queue(name)
	case "MMCKQueue":
		return cd.NewQueue(name)
	case "ResourcePool":
		return cd.NewResourcePool(name)
	case "Batcher":
		return cd.NewBatcher(name)
	case "Link":
		return cd.NewNetworkLink(name)
	case "SortedFile":
		return cd.NewSortedFile(name)
	case "HeapFile":
		return cd.NewHeapFile(name)
	case "TestNative":
		return NewTestNative(name)
	}
	panic(fmt.Sprintf("Native component not registered: %s", name))
}

func Native_log(eval *SimpleEval, currTime *core.Duration, args ...Value) (result Value, returned bool) {
	for _, arg := range args {
		fmt.Printf("LOG: %s\n", arg.String())
	}
	return Nil, false
}

func Native_delay(eval *SimpleEval, currTime *core.Duration, args ...Value) (result Value, returned bool) {
	if len(args) != 1 {
		panic("delay expects exactly one argument")
	}
	result = args[0]
	if i, err := result.GetInt(); err == nil {
		*currTime += core.Duration(i)
		result.Time += core.Duration(i)
	} else if f, err := result.GetFloat(); err == nil {
		*currTime += f
		result.Time += f
	} else {
		panic("delay value should have been int or float. type checking failed")
	}
	return
}
