//go:build js && wasm

package main

import (
	"context"
	"errors"
	"fmt"
	"syscall/js"
)

// jsFetcher implements loader.Fetcher with the browser's fetch, so the worker
// links no net/http (#127). Fetch blocks its goroutine until the promise
// settles. wasmhost answers each request on its own goroutine, so the event
// loop keeps running meanwhile (#53).
type jsFetcher struct{}

func (jsFetcher) Fetch(ctx context.Context, url string) ([]byte, error) {
	abort := js.Global().Get("AbortController").New()
	opts := js.Global().Get("Object").New()
	opts.Set("signal", abort.Get("signal"))

	type result struct {
		data []byte
		err  error
	}
	done := make(chan result, 1)

	var onBody, onResponse, onError js.Func
	onError = js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- result{err: errors.New(args[0].Call("toString").String())}
		return nil
	})
	onBody = js.FuncOf(func(_ js.Value, args []js.Value) any {
		buf := js.Global().Get("Uint8Array").New(args[0])
		data := make([]byte, buf.Get("length").Int())
		js.CopyBytesToGo(data, buf)
		done <- result{data: data}
		return nil
	})
	onResponse = js.FuncOf(func(_ js.Value, args []js.Value) any {
		resp := args[0]
		if status := resp.Get("status").Int(); status != 200 {
			done <- result{err: fmt.Errorf("HTTP %d %s", status, resp.Get("statusText").String())}
			return nil
		}
		resp.Call("arrayBuffer").Call("then", onBody, onError)
		return nil
	})
	defer onError.Release()
	defer onBody.Release()
	defer onResponse.Release()

	js.Global().Call("fetch", url, opts).Call("then", onResponse, onError)
	select {
	case r := <-done:
		return r.data, r.err
	case <-ctx.Done():
		abort.Call("abort")
		<-done
		return nil, ctx.Err()
	}
}
