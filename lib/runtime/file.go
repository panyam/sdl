package runtime

import (
	"log"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/ir"
	"github.com/panyam/sdl/lib/value"
)

// FileInstance is a loaded SDL file: the program its systems link to, and
// its own module in that program.
type FileInstance struct {
	Runtime *Runtime
	Program *ir.Program
	Module  *ir.Module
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
	sysIR := f.system(systemName)
	if sysIR == nil {
		log.Println("error getting system: ", systemName, " not found")
		return nil, 0
	}

	sysInst := NewSystemInstance(f, sysIR)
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
