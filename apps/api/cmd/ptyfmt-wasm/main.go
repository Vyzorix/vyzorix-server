//go:build js && wasm

// Command ptyfmt-wasm exposes the server's terminal formatter to the browser.
//
// Local mode is the console talking to the phone's loopback port, so the server
// never sees those bytes and its formatting never runs. Rather than write the
// shaping a second time (and let the two drift), the *same* Go formatter is
// compiled to WebAssembly and run in a Web Worker: one implementation, and the
// work stays off the browser's main thread — which is why it was moved out of the
// browser in the first place.
//
// The export is deliberately synchronous: the worker owns the asynchrony, so a
// chunk in is a chunk out with no promise plumbing inside the sandbox.
package main

import (
	"syscall/js"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/terminalformat"
)

func main() {
	registry := make(map[int]*terminalformat.PTYFormatter)
	next := 1

	api := js.Global().Get("Object").New()

	// create(highlight) -> handle
	api.Set("create", js.FuncOf(func(_ js.Value, args []js.Value) any {
		highlight := true
		if len(args) > 0 {
			highlight = args[0].Truthy()
		}

		handle := next
		next++
		registry[handle] = terminalformat.NewPTYFormatter(highlight)

		return handle
	}))

	// format(handle, bytes) -> bytes
	api.Set("format", js.FuncOf(func(_ js.Value, args []js.Value) any {
		formatter := lookup(registry, args)
		if formatter == nil || len(args) < 2 {
			return emptyBytes()
		}

		input := make([]byte, args[1].Get("length").Int())
		js.CopyBytesToGo(input, args[1])

		return toJS(formatter.Format(input))
	}))

	// flush(handle) -> bytes
	api.Set("flush", js.FuncOf(func(_ js.Value, args []js.Value) any {
		formatter := lookup(registry, args)
		if formatter == nil {
			return emptyBytes()
		}

		return toJS(formatter.Flush())
	}))

	// typed(handle, bytes): the user typed this, so the shell's echo is not shaped.
	api.Set("typed", js.FuncOf(func(_ js.Value, args []js.Value) any {
		formatter := lookup(registry, args)
		if formatter != nil && len(args) > 1 {
			input := make([]byte, args[1].Get("length").Int())
			js.CopyBytesToGo(input, args[1])
			formatter.Typed(input)
		}

		return nil
	}))

	// highlight(handle, on): the viewer toggled colouring mid-session.
	api.Set("highlight", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if formatter := lookup(registry, args); formatter != nil && len(args) > 1 {
			formatter.SetHighlight(args[1].Truthy())
		}

		return nil
	}))

	// reset(handle): a reattached session starts on a clean line boundary.
	api.Set("reset", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if formatter := lookup(registry, args); formatter != nil {
			formatter.Reset()
		}

		return nil
	}))

	// release(handle): the session is gone.
	api.Set("release", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 {
			delete(registry, args[0].Int())
		}

		return nil
	}))

	js.Global().Set("vyzorixPtyFormat", api)

	// Block forever: the runtime exits when main returns, and every export is a
	// callback the JavaScript side keeps alive.
	select {}
}

func lookup(registry map[int]*terminalformat.PTYFormatter, args []js.Value) *terminalformat.PTYFormatter {
	if len(args) == 0 {
		return nil
	}

	return registry[args[0].Int()]
}

func emptyBytes() js.Value {
	return js.Global().Get("Uint8Array").New(0)
}

func toJS(data []byte) js.Value {
	if len(data) == 0 {
		return emptyBytes()
	}

	out := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(out, data)

	return out
}
