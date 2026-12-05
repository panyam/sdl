package decl

import (
	"fmt"
	"reflect"

	"github.com/panyam/sdl/lib/components"
	"github.com/panyam/sdl/lib/value"
)

type Value = value.Value

type WrappedComponent interface {
	Init()
}

type NWBase[W WrappedComponent] struct {
	Name     string
	Modified bool
	Wrapped  W
}

func NewNWBase[W WrappedComponent](name string, wrapped W) NWBase[W] {
	return NWBase[W]{Name: name, Modified: true, Wrapped: wrapped}
}

// SetArrivalRate forwards the rate to the wrapped component for contention
// modeling. A wrapped component without an arrival-rate model ignores it and
// returns nil, the same as an unwrapped one in ComponentInstance.SetArrivalRate.
func (s *NWBase[W]) SetArrivalRate(method string, rate float64) error {
	if setter, ok := any(s.Wrapped).(interface{ SetArrivalRate(string, float64) error }); ok {
		return setter.SetArrivalRate(method, rate)
	}
	return nil
}

// GetArrivalRate returns the arrival rate for a specific method.
func (s *NWBase[W]) GetArrivalRate(method string) float64 {
	if getter, ok := any(s.Wrapped).(interface{ GetArrivalRate(string) float64 }); ok {
		return getter.GetArrivalRate(method)
	}
	return -1
}

// GetTotalArrivalRate returns the sum of all method arrival rates.
func (s *NWBase[W]) GetTotalArrivalRate() float64 {
	if getter, ok := any(s.Wrapped).(interface{ TotalArrivalRate() float64 }); ok {
		return getter.TotalArrivalRate()
	}
	return -1
}

// GetFlowPattern provides flow analysis, delegating to wrapped component if it supports it
func (b *NWBase[W]) GetFlowPattern(method string, inputRate float64) components.FlowPattern {
	// Check if the wrapped component implements FlowAnalyzable
	if flowAnalyzable, ok := any(b.Wrapped).(components.FlowAnalyzable); ok {
		// Delegate to the component's implementation
		return flowAnalyzable.GetFlowPattern(method, inputRate)
	}

	// Default behavior for non-flow-analyzable components:
	// - No outflows (leaf component)
	// - Perfect success rate (infinite capacity)
	// - Minimal service time
	return components.FlowPattern{
		Outflows:      map[string]float64{}, // No downstream flows
		SuccessRate:   1.0,                  // Always succeeds (infinite capacity)
		Amplification: 1.0,                  // No amplification
		ServiceTime:   0.001,                // 1ms default service time
	}
}

// RateScale forwards to the wrapped component when it is a
// components.RateScaler, and otherwise leaves the rate alone.
func (b *NWBase[W]) RateScale(method string, inputRate float64) float64 {
	if scaler, ok := any(b.Wrapped).(components.RateScaler); ok {
		return scaler.RateScale(method, inputRate)
	}
	return 1
}

// GetUtilizationInfo provides utilization information, delegating to wrapped component if it supports it
func (b *NWBase[W]) GetUtilizationInfo() []components.UtilizationInfo {
	// Check if the wrapped component implements UtilizationProvider
	if provider, ok := any(b.Wrapped).(components.UtilizationProvider); ok {
		// Delegate to the component's implementation
		infos := provider.GetUtilizationInfo()
		// Update component paths to include this component's name
		for i := range infos {
			if b.Name != "" {
				infos[i].ComponentPath = b.Name + "." + infos[i].ComponentPath
			}
		}
		return infos
	}

	// Default: no utilization info for components that don't provide it
	return []components.UtilizationInfo{}
}

func (n *NWBase[W]) Set(name string, val value.Value) error {
	n.Modified = true

	// Use reflection to set the field on the wrapped component
	objVal := reflect.ValueOf(n.Wrapped)

	// Dereference pointers until we get to a struct
	for objVal.Kind() == reflect.Ptr {
		if objVal.IsNil() {
			return fmt.Errorf("cannot set field on nil pointer")
		}
		objVal = objVal.Elem()
	}

	// Find the field by name
	field := objVal.FieldByName(name)
	if !field.IsValid() {
		return fmt.Errorf("field '%s' not found in component type %s", name, objVal.Type())
	}

	if !field.CanSet() {
		return fmt.Errorf("field '%s' cannot be set (unexported or immutable)", name)
	}

	// Convert the value.Value to the appropriate Go type and set the field
	switch field.Kind() {
	case reflect.Float64:
		if val.Type == value.FloatType {
			field.SetFloat(val.Value.(float64))
		} else if val.Type == value.IntType {
			field.SetFloat(float64(val.Value.(int64)))
		} else {
			return fmt.Errorf("cannot set field '%s': value of type %s is not assignable to field of type float64",
				name, val.Type)
		}
	case reflect.Int, reflect.Int64:
		if val.Type == value.IntType {
			field.SetInt(val.Value.(int64))
		} else {
			return fmt.Errorf("cannot set field '%s': value of type %s is not assignable to field of type int",
				name, val.Type)
		}
	case reflect.Bool:
		if val.Type == value.BoolType {
			field.SetBool(val.Value.(bool))
		} else {
			return fmt.Errorf("cannot set field '%s': value of type %s is not assignable to field of type bool",
				name, val.Type)
		}
	case reflect.String:
		if val.Type == value.StrType {
			field.SetString(val.Value.(string))
		} else {
			return fmt.Errorf("cannot set field '%s': value of type %s is not assignable to field of type string",
				name, val.Type)
		}
	case reflect.Uint, reflect.Uint64:
		if val.Type == value.IntType {
			field.SetUint(uint64(val.Value.(int64)))
		} else {
			return fmt.Errorf("cannot set field '%s': value of type %s is not assignable to field of type uint",
				name, val.Type)
		}
	default:
		return fmt.Errorf("unsupported field type for field '%s': %s", name, field.Kind())
	}

	return nil
}

// ParamNames lists the wrapped component's exported fields that Get and Set
// can convert (float64, int, int64, uint, uint64, bool, string), in field order,
// including fields promoted from embedded structs, since Set reaches those too.
// common.sdl declares these as the native's params, and a test keeps the two
// in step (#136).
func (n *NWBase[W]) ParamNames() (out []string) {
	objVal := reflect.ValueOf(n.Wrapped)
	for objVal.Kind() == reflect.Ptr {
		if objVal.IsNil() {
			return nil
		}
		objVal = objVal.Elem()
	}
	if objVal.Kind() != reflect.Struct {
		return nil
	}
	for _, f := range reflect.VisibleFields(objVal.Type()) {
		if !f.IsExported() || f.Anonymous {
			continue
		}
		switch f.Type.Kind() {
		case reflect.Float64, reflect.Int, reflect.Int64, reflect.Uint, reflect.Uint64, reflect.Bool, reflect.String:
			out = append(out, f.Name)
		}
	}
	return out
}

func (n *NWBase[W]) Get(name string) (v value.Value, ok bool) {
	// Use reflection to get the field from the wrapped component
	objVal := reflect.ValueOf(n.Wrapped)

	// Dereference pointers until we get to a struct
	for objVal.Kind() == reflect.Ptr {
		if objVal.IsNil() {
			return value.Value{}, false
		}
		objVal = objVal.Elem()
	}

	// Find the field by name
	field := objVal.FieldByName(name)
	if !field.IsValid() {
		return value.Value{}, false
	}

	// Convert the field value to a value.Value
	var err error
	switch field.Kind() {
	case reflect.Float64:
		v, err = value.NewValue(value.FloatType, field.Float())
	case reflect.Int, reflect.Int64:
		v, err = value.NewValue(value.IntType, field.Int())
	case reflect.Bool:
		v, err = value.NewValue(value.BoolType, field.Bool())
	case reflect.String:
		v, err = value.NewValue(value.StrType, field.String())
	case reflect.Uint, reflect.Uint64:
		v, err = value.NewValue(value.IntType, int64(field.Uint()))
	default:
		return value.Value{}, false
	}

	if err != nil {
		return value.Value{}, false
	}
	return v, true
}
