//go:build js && wasm

package main

import "syscall/js"

func main() {
	js.Global().Set("goPlayRun", js.FuncOf(func(this js.Value, args []js.Value) any {
		src := args[0].String()
		return js.Global().Get("Promise").New(js.FuncOf(func(this js.Value, pa []js.Value) any {
			resolve := pa[0]
			go func() {
				r := Run(src)
				o := js.Global().Get("Object").New()
				o.Set("out", r.Out)
				o.Set("err", r.Err)
				o.Set("exit", r.Exit)
				o.Set("compile", r.Compile)
				o.Set("ms", r.Elapsed)
				resolve.Invoke(o)
			}()
			return nil
		}))
	}))
	js.Global().Set("goPlayFormat", js.FuncOf(func(this js.Value, args []js.Value) any {
		out, err := Format(args[0].String())
		o := js.Global().Get("Object").New()
		o.Set("out", out)
		o.Set("err", err)
		return o
	}))
	js.Global().Set("goPlayReady", true)
	select {}
}
