package runtime

import (
	"fmt"
	"math/rand"
	"reflect"

	"github.com/panyam/sdl/lib/core"
	"github.com/panyam/sdl/lib/value"
)

// InvokeMethod uses reflection to call the method on the underlying NativeValue.
// We need to place some restrictions on the kinds of values that can be returned by the native object
// Options are:
//
// Option 1 - Only return Value objects
//
// Here it is upto the caller to convert native values to Value objects.  For example HashIndex.Find()
// current returns a a Outcomes[AccessResult] type and converting this is a matter of converting each AccessREsult into
// a TupleValue and returning the final Outcomes (eg Outcomes[AccessResult] -> Value(Outcomes[Tuple[latency, result]])
//
// Option 2 - Only return Outcome[Value] objects
//
// Slightly simpler than Option 1 - in that only intermediate values are to be converted to tuples.  But the problem
// here is we are forcing only Outcome types as returns - we lose the ability to do arbitrary functions (eg expose sin,
// cos, tan etc).
//
// Option 3 - Only return Outcome[X] where X meets a certain interface
//
//	eg X must be samplable?  or is a samplable over tuples of (latency, Value)
//
//  This makes sampling easier but we could that in Value too (eg Samplables in a Value)
//
// We could allow option 1 AND option 2 - and do the right conversion in the Wrapper.  Eg if Outcoems[Value] was
// returned the wrapper would convert it to an Value{Value: returnedVal, Type: ..}
//
// There is another aspect ot consider.  That is time.  In SDL, delays are first class citizens.  However when calling
// native methods it is not clear how time moves.   Ie the method returns Outcomes (or Values) but the time is part of
// the "value" within the Outcome.   So the return value MUST be explicitly timed as well well valued instead of
// implicitlly.
//
// We have a few options to do this:
// 1. Have native functions returned a Tuple (or Outcome[Tuple]) of the form (Value, Time).  Ie the given value "incurs"
// a certain delay.   Having the time be part of every value means it is now a first class citizen!  A small distinction
// is the Time can either a fixed value or a function that returns value - but this is a minor interface detail.
//
// 2. Since we need time to be every where (and we are also passing currTime everywhere) - why not just make our Value
// object also take a Time as a member - this way every Value has this built in and no need to think about tuples etc?
//
// Taking a middle ground - we have now added a Time member to the Value type - this is only used by native functions.
// If this works well we can port the rest too

func InvokeMethod(nativeValue any, methodName string, args []Value, currTime *core.Duration, rnd *rand.Rand, shouldSample bool) (val Value, err error) {
	if val, err = callNative(nativeValue, methodName, args); err != nil || !shouldSample {
		return
	}
	return sampleNative(nativeValue, methodName, val, currTime, rnd)
}

// callNative calls the method named methodName on nativeValue and returns
// what it returned, unsampled.
func callNative(nativeValue any, methodName string, args []Value) (val Value, err error) {
	// 1. Find the method on the GoInstance using reflection.
	instanceVal := reflect.ValueOf(nativeValue)
	methodVal := instanceVal.MethodByName(methodName)
	// log.Println("MV: ", methodVal)
	// compInstance := nativeValue.(*ComponentInstance)
	// log.Println("CompInst: ", compInstance, compInstance.ComponentDecl)
	if !methodVal.IsValid() {
		err = fmt.Errorf("method '%s' not found on native component '%s' (type %T)", methodName, "NoName", nativeValue)
		return
	}
	methodType := methodVal.Type()

	// 2. Here we assume that the caller already has all the values evaluated before entering here.
	// Temporary Workaround - Only caveat is the OpNode types - we will assume those are not what are being passed around for now.
	goArgs := make([]reflect.Value, methodType.NumIn()) // NumIn includes receiver if method value is bound
	if !methodType.IsVariadic() && len(args) != methodType.NumIn() {
		err = fmt.Errorf("argument count mismatch for native method '%s': expected %d, got %d", methodName, methodType.NumIn(), len(args))
		return
	}
	// TODO: Handle variadic methods

	// Convert Value to go values
	for i := range methodType.NumIn() {
		argValue := args[i].Value
		paramType := methodType.In(i)
		argVal := reflect.ValueOf(argValue)

		// Check type compatibility (more robust check needed)
		if !argVal.Type().ConvertibleTo(paramType) {
			err = fmt.Errorf("type mismatch for argument %d of native method '%s': expected %s, got %s", i, methodName, paramType, argVal.Type())
			return
		}
		// Convert if necessary (e.g., int64 to int)
		goArgs[i] = argVal.Convert(paramType)
	}

	// 3. Call the method using reflection.
	results := methodVal.Call(goArgs)

	/*
		// 4. Process the result. Assume native methods return *core.Outcomes[V] or (result, error).
		if len(results) == 0 {
			// Method returns void, treat as NilNode? Or maybe identity state?
			val.Type = OpNodeType
			val.Value = &LeafNode{State: createIdentityState()}
			return
		}
	*/

	var returnVal any = results[0].Interface()
	var returnErr error = nil
	if len(results) > 1 {
		if errInter, ok := results[len(results)-1].Interface().(error); ok {
			returnErr = errInter // Last value is error
			if len(results) > 1 {
				returnVal = results[0].Interface() // First is main result
			} else {
				returnVal = nil // Only error was returned
			}
		}
	}
	if returnErr != nil {
		err = fmt.Errorf("native method '%s' call failed: %w", methodName, returnErr)
		return
	}
	if returnVal == nil {
		val.Type = value.NilType
		val.Value = Nil
		return
	}

	return returnVal.(Value), nil
}

// sampleNative draws one value from a native method's result when it is a
// distribution, and moves currTime on by the value's time.
func sampleNative(nativeValue any, methodName string, val Value, currTime *core.Duration, rnd *rand.Rand) (Value, error) {
	if val.Type.Tag == value.TypeTagOutcomes {
		out, ok := val.OutcomesVal().Sample(rnd)
		if !ok {
			return out, fmt.Errorf("failed to sample outcomes from native method '%s' (type %T)", methodName, nativeValue)
		}
		val = out
	}
	*currTime += val.Time
	return val, nil
}
