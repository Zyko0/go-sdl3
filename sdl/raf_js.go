//go:build js

package sdl

import "syscall/js"

// WaitAnimationFrame parks the calling goroutine until the browser's next
// requestAnimationFrame callback fires, and returns that callback's
// DOMHighResTimeStamp (milliseconds on the performance.now clock: the time
// the browser started producing the upcoming frame).
//
// It is for programs that run their own blocking loop instead of RunLoop:
// a desktop-style "for running { poll; draw; Present }" loop, a modal dialog
// with its own loop, a scripted sequence of screens. On desktop such loops are
// paced by a VSync present; in the browser Present returns at once, and the
// canvas is only composited when the program yields to the browser. Calling
// WaitAnimationFrame after Present does both: one frame per display refresh,
// and a yield. A loop that never yields shows nothing and freezes the tab.
//
// As in RunLoop, the JS callbacks only send on a channel; the blocking
// happens on the calling goroutine.
//
// Browsers throttle or suspend requestAnimationFrame in background tabs; to
// avoid blocking forever there, a 250 ms setTimeout acts as a fallback tick
// (returning the current performance.now instead of a frame timestamp).
func WaitAnimationFrame() float64 {
	ch := make(chan float64, 1)
	var rafID, timerID js.Value
	raf := js.FuncOf(func(this js.Value, args []js.Value) any {
		js.Global().Call("clearTimeout", timerID)
		ts := 0.0
		if len(args) > 0 {
			ts = args[0].Float()
		}
		ch <- ts
		return nil
	})
	timer := js.FuncOf(func(this js.Value, args []js.Value) any {
		js.Global().Call("cancelAnimationFrame", rafID)
		ch <- js.Global().Get("performance").Call("now").Float()
		return nil
	})
	rafID = js.Global().Call("requestAnimationFrame", raf)
	timerID = js.Global().Call("setTimeout", timer, 250)
	ts := <-ch
	raf.Release()
	timer.Release()
	return ts
}
