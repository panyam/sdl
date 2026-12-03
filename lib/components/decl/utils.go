package decl

import (
	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/value"
)

func Ar2Value(ar core.AccessResult) Value {
	out, err := value.NewValue(value.BoolType, ar.Success)
	if err != nil {
		panic(err)
	}
	out.Time = ar.Latency
	return out
}

func Dur2Value(ar core.Duration) Value {
	out, err := value.NewValue(value.BoolType, true)
	if err != nil {
		panic(err)
	}
	out.Time = ar
	return out
}

func Bool2Value(success bool, latency core.Duration) Value {
	out, err := value.NewValue(value.BoolType, success)
	if err != nil {
		panic(err)
	}
	out.Time = latency
	return out
}

func OutcomesToValue(outcomes *core.Outcomes[core.AccessResult]) (v value.Value) {
	out := core.Map(outcomes, Ar2Value)
	outType := value.OutcomesType(value.BoolType)
	v, e := value.NewValue(outType, out)
	if e != nil {
		panic(e)
	}
	return v
}

func OutcomesOfDurationsToValue(outcomes *core.Outcomes[core.Duration]) (v value.Value) {
	out := core.Map(outcomes, Dur2Value)
	outType := value.OutcomesType(value.FloatType)
	v, e := value.NewValue(outType, out)
	if e != nil {
		panic(e)
	}
	return v
}
