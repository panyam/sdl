package runtime

// ObjectInstance is what an instance has whether SDL or Go implements it.
type ObjectInstance struct {
	// Where the component is defined
	File *FileInstance

	// Whether the component is native or not. A native component keeps its
	// params and dependencies in NativeInstance.
	IsNative       bool
	NativeInstance NativeObject
}

type NativeObject interface {
	Set(name string, value Value) error
	Get(name string) (Value, bool)
}
