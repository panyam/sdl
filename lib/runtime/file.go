package runtime

import (
	"log"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// FileInstance is a loaded SDL file: the linked program the engine runs, and
// the AST that the flow solver, the path traversal and the diagram still read
// until #116 moves them to the program.
type FileInstance struct {
	Runtime *Runtime
	Decl    *FileDecl
	Program *ir.Program
	Module  *ir.Module

	componentDecls map[ir.Ref]*decl.ComponentDecl
}

func newFileInstance(r *Runtime, file *FileDecl, program *ir.Program, componentDecls map[ir.Ref]*decl.ComponentDecl) *FileInstance {
	return &FileInstance{Runtime: r, Decl: file, Program: program, Module: program.Module(file.FullPath), componentDecls: componentDecls}
}

// Env returns a fresh environment for a system's instances.
func (f *FileInstance) Env() *Env[Value] {
	return value.NewEnv[Value](nil)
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
	sysIR := f.system(systemName)
	if sysIR == nil {
		log.Println("error getting system: ", systemName, " was not linked")
		return nil, 0
	}

	sysInst := NewSystemInstance(f, system, sysIR)
	var currTime core.Duration
	if init {
		// Initialize the system — wire components
		se := NewSimpleEval(f, nil)
		env := f.Env()
		se.EvalInitSystem(sysInst, env, &currTime)
		sysInst.Env = env
		sysInst.ResolveGenerators()
		sysInst.ResolveMetrics()
	}
	return sysInst, currTime
}

func (f *FileInstance) system(name string) *ir.System {
	if f.Module == nil {
		return nil
	}
	for _, s := range f.Module.Systems {
		if s.Name == name {
			return s
		}
	}
	return nil
}
