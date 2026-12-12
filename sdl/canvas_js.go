//go:build js

package sdl

import (
	"strconv"
	"strings"
	"syscall/js"

	"github.com/Zyko0/go-sdl3/internal"
)

// sizeCanvas gives the Emscripten canvas a CSS size of w×h pixels. It must run
// before SDL_CreateWindow / SDL_CreateWindowAndRenderer.
//
// SDL's Emscripten backend (SDL_emscriptenvideo.c, Emscripten_CreateWindow)
// sets the canvas to 1×1 and reads back its CSS size to decide whether the
// page controls the size: if floor(css_w) != 1 it adopts (int)css_w as the
// window width. With no CSS size, Chrome measures that 1-pixel canvas as
// slightly less than 1 CSS pixel at most fractional device pixel ratios
// (0.998 at 1.111, i.e. 110% zoom or a fractional desktop scale), so the
// window, and the canvas, come out 0×0 and nothing is drawn.
//
// With the CSS size set here the check reads back exactly w×h at any pixel
// ratio, and SDL takes the page-controlled-size path.
func sizeCanvas(w, h int32) {
	canvas := js.Global().Get("Module").Get("canvas")
	if !canvas.Truthy() {
		return
	}
	style := canvas.Get("style")
	if !style.Truthy() {
		return
	}
	style.Set("width", strconv.Itoa(int(w))+"px")
	style.Set("height", strconv.Itoa(int(h))+"px")
}

// fixWindowSize sets the size of win (an SDL_Window* address in the module)
// to the canvas CSS size from sizeCanvas, when the two differ. Call it after
// every SDL call that creates the window's Emscripten side: window creation,
// and renderer creation, which recreates the window to add SDL_WINDOW_OPENGL.
//
// Emscripten_CreateWindow takes the window size from the canvas CSS size as
// (int)css_w. At some fractional device pixel ratios Chrome measures the
// 800-pixel canvas a hair short (799.99 at 1.111), which truncates to 799.
// SDL_SetWindowSize then sets the canvas backing store to the full size and
// sends the resize, so the window and renderer get the size the program asked
// for. SDL's browser-resize handler leaves non-resizable windows alone, and
// rounds the CSS size for resizable ones, so the correction holds.
//
// A canvas the page sized itself (no "<n>px" inline style) is left alone.
func fixWindowSize(win js.Value) {
	if win.Type() != js.TypeNumber || win.Int() == 0 {
		return
	}
	module := js.Global().Get("Module")
	canvas := module.Get("canvas")
	if !canvas.Truthy() {
		return
	}
	style := canvas.Get("style")
	w, errW := strconv.Atoi(strings.TrimSuffix(style.Get("width").String(), "px"))
	h, errH := strconv.Atoi(strings.TrimSuffix(style.Get("height").String(), "px"))
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return
	}
	internal.StackSave()
	defer internal.StackRestore()
	pw := internal.StackAlloc(4)
	ph := internal.StackAlloc(4)
	if !module.Call("_SDL_GetWindowSize", win, pw, ph).Truthy() {
		return
	}
	if internal.GetValue(pw, "i32").Int() == w && internal.GetValue(ph, "i32").Int() == h {
		return
	}
	module.Call("_SDL_SetWindowSize", win, w, h)
}

// fixRendererWindowSize applies fixWindowSize to the window of renderer ren
// (an SDL_Renderer* address in the module).
func fixRendererWindowSize(ren js.Value) {
	if ren.Type() != js.TypeNumber || ren.Int() == 0 {
		return
	}
	fixWindowSize(js.Global().Get("Module").Call("_SDL_GetRenderWindow", ren))
}
