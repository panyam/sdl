package runtime

import (
	"fmt"
	"log"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/value"
)

// Runtime information about a Filedecl and its initial environment
type FileInstance struct {
	Runtime *Runtime
	Decl    *FileDecl
	env     *Env[Value]
}

func NewFileInstance(r *Runtime, file *FileDecl) *FileInstance {
	inst := &FileInstance{Runtime: r, Decl: file}
	return inst
}

func (f *FileInstance) Env() *Env[Value] {
	if f.env == nil {
		f.env = value.NewEnv[Value](nil)
		// Now push all the methods etc here
		defns, err := f.Decl.AllDefinitions()
		ensureNoErr(err)
		for defname, defn := range defns {
			var methodDecl *MethodDecl
			if n, ok := defn.(*MethodDecl); ok {
				methodDecl = n
			} else if n, ok := defn.(*ImportDecl); ok {
				if _, ok := n.ResolvedItem.(*ImportDecl); ok {
					panic("where should we handle recursive imports - in the loader?")
				}
				if n2, ok := n.ResolvedItem.(*MethodDecl); ok {
					methodDecl = n2
				}
			}
			if methodDecl != nil {
				methodType := decl.MethodType(methodDecl)
				methodVal := &value.MethodValue{
					Method: methodDecl, SavedEnv: f.env.Push(), IsNative: methodDecl.IsNative,
				}
				val, err := NewValue(methodType, methodVal)
				ensureNoErr(err)
				f.env.Set(defname, val)
			}
		}
	}
	return f.env.Push()
}

// Initialize a new system with the given name.
// Returns nil if system name is invalid
// If init is true then the initializer commands are also run for the system along with a new env
// that is created and set for the System as it's "initial" environment which will be used for
// all further system/method invocations
func (f *FileInstance) NewSystem(systemName string, init bool) (*SystemInstance, core.Duration) {
	system, err := f.Decl.GetSystem(systemName)
	if err != nil {
		log.Println("error getting system: ", err)
		return nil, 0
	}

	sysInst := NewSystemInstance(f, system)
	var currTime core.Duration
	if init {
		// Initialize the system — wire components
		se := NewSimpleEval(f, nil)
		env := f.Env().Push() // Create new environment for system
		se.EvalInitSystem(sysInst, env, &currTime)
		sysInst.Env = env
		sysInst.ResolveGenerators()
		sysInst.ResolveMetrics()
	}
	return sysInst, currTime
}

// GetComponentDecl returns the ComponentDecl for the given name even if it is an import by resolving to the original source
func (f *FileInstance) GetComponentDecl(name string) (*ComponentDecl, error) {
	def, err := f.Decl.GetDefinition(name)
	if err != nil {
		log.Println("error getting component definition: ", err)
		return nil, err
	}

	compDecl, ok := def.(*decl.ComponentDecl)
	if !ok {
		// see if it is an import
		importDecl, ok := def.(*decl.ImportDecl)
		if ok {
			importedFS, err := f.Runtime.Loader.LoadFile(importDecl.ResolvedFullPath, f.Decl.FullPath, 0)
			if err != nil {
				return nil, err
			}
			def, _ = importedFS.FileDecl.GetDefinition(importDecl.ImportedItem.Value)
			compDecl, _ = def.(*decl.ComponentDecl)
		}
	}

	if compDecl == nil {
		log.Println("error getting component definition: ", name, " is not a component")
		return nil, fmt.Errorf("definition is not a component")
	}
	return compDecl, nil
}

// GetEnumDecl returns the EnumDecl for the given name even if it is an import by resolving to the original source
func (f *FileInstance) GetEnumDecl(name string) (*EnumDecl, error) {
	def, err := f.Decl.GetDefinition(name)
	if err != nil {
		log.Println("error getting enum definition: ", err)
		return nil, err
	}

	enumDecl, ok := def.(*decl.EnumDecl)
	if !ok {
		// see if it is an import
		importDecl, ok := def.(*decl.ImportDecl)
		if ok {
			importedFS, err := f.Runtime.Loader.LoadFile(importDecl.ResolvedFullPath, f.Decl.FullPath, 0)
			if err != nil {
				return nil, err
			}
			def, _ = importedFS.FileDecl.GetDefinition(importDecl.ImportedItem.Value)
			enumDecl, _ = def.(*decl.EnumDecl)
		}
	}

	if enumDecl == nil {
		log.Println("error getting enum definition: ", name, " is not a enum")
		return nil, fmt.Errorf("definition is not a enum")
	}
	return enumDecl, nil
}
