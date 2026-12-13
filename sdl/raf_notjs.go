//go:build !js

package sdl

// WaitAnimationFrame returns 0 immediately outside the browser: there,
// a renderer with VSync enabled (Renderer.SetVSync) already paces
// Renderer.Present to the display. It exists so that a loop calling it after
// Present compiles unchanged on every platform; see the js version.
func WaitAnimationFrame() float64 {
	return 0
}
