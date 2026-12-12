# go-sdl3 (wasm fork) — notes for Claude

Pure-Go SDL3 bindings (no CGo). Native platforms link the SDL3 dynamic library
at runtime via `ebitengine/purego` (`*_functions.gen_impl.go`, build tag `!js`).
The browser/WebAssembly target instead calls an Emscripten-compiled SDL3 module
through `syscall/js` (`*_functions_js.go`, build tag `js`).

This fork of [Zyko0/go-sdl3](https://github.com/Zyko0/go-sdl3) adds the browser
(`js`/`wasm`) target. Work happens on the **`wasm-render-fixes`** branch (the
former parallel branch `wasm-support` was merged into it — see history note at
the end). The module path is still `github.com/Zyko0/go-sdl3`, so a downstream
filesystem `replace github.com/Zyko0/go-sdl3 => ../go-sdl3-wasm` is seamless.

## Architecture

- SDL3 + SDL3_image + SDL3_ttf + SDL3_mixer (with OGG/FLAC/MP3/MIDI decoders and
  a Web Audio backend) are compiled to a single Emscripten module:
  `cmd/wasmsdl/assets/{sdl.js,sdl.wasm}`. Exports are `_SDL_*`, `_IMG_*`,
  `_TTF_*`, `_MIX_*` (grep `sdl.js` / `strings sdl.wasm`). The build recipe is
  `.docker/emscripten-build/Dockerfile`; when relinking, force-link the static
  archives (`-Wl,--whole-archive`) or `EXPORT_ALL` drops unreferenced symbols.
- `cmd/wasmsdl` builds the user program with `GOOS=js GOARCH=wasm` and bundles
  it with `index.html`, `wasm_exec.js`, and the prebuilt module. Run with
  `go run ./cmd/wasmsdl serve ./path/to/app`.
- Go bindings for js live in `*/*_functions_js.go` as `iXxx` closures that
  marshal args and call `js.Global().Get("Module").Call("_SDL_Xxx", ...)`.
- The program's frame loop must go through `sdl.RunLoop`. On js it paces
  iterations with `requestAnimationFrame` but runs the callback **on the
  goroutine that called RunLoop** (the main goroutine), NOT via
  `emscripten_set_main_loop`. Rule learned the hard way: user code that
  *blocks* (sleep/channel waits) inside a `js.FuncOf` callback pins the tab's
  main thread inside the Go scheduler (`findRunnable` never pauses back to the
  event loop), while the same blocking code on the main goroutine pauses
  cleanly. So JS callbacks must only signal channels; all user code runs on
  Go-owned goroutines. (Also: a hand-written `for { PollEvent; SDL_Delay }`
  loop freezes the tab — `SDL_Delay` is a no-op on js; use `time.Sleep`.)
- The js bindings are maintained by `cmd/jsgen` (`task gen-js LIBRARY=<lib>`).
  It updates `<lib>_functions_js.go` **in place**: a body whose first line is
  `panic("not implemented on js")` is a stub and gets regenerated; every other
  body is treated as hand-written and kept byte for byte. So fixing a binding
  by hand in the js file is durable. Functions with no web backend panic with
  `"not supported on js: <reason>"` and are listed in `js_unsupported` in
  `cmd/internal/assets/config/<lib>.json`. Remaining stubs (2026-12): sdl 59
  not implemented + 67 not supported, ttf 1 not supported, img/mixer none.

## Root-cause bugs (fixed) that blocked all browser rendering

1. **Canvas had no size → 0×0 window → nothing rendered.** SDL's Emscripten
   backend reads the window size back from the canvas layout size. The
   original `index.html` styled the canvas as a flex container, which collapsed
   it. Our `cmd/wasmsdl/assets/index.html` leaves the canvas CSS size unset, so
   the layout size follows the element size that SDL sets at window creation.
   (Until the upstream merge we also forced the CSS size from Go, in
   `sizeCanvas`; with upstream's SDL build that is unnecessary: verified
   headless 2026-12-12, a 320×200 window gives a 320×200 canvas with no CSS
   size set.) Side effect: a window larger than the browser viewport now
   overflows with scrollbars instead of being squeezed by flexbox.
2. **`sdl.RunLoop`**: see Architecture. Upstream adopted the same design.
3. **`cmd/wasmsdl` couldn't find `wasm_exec.js`** under `go run`: it now falls
   back to `go env GOROOT` (fixed both here and upstream).

## js bindings — rules

Upstream's memory model (#90–#92, merged 2026-12) replaced the hand-rolled one
this fork used. Go and Emscripten have **separate linear memories**; Go
pointers always hold Go addresses, and heap memory is reached through a
registered Go stand-in (`internal/memory_js.go`):

- **Handle / SDL-allocated struct returns**: `internal.NewObject[T](ret)` gives
  the stand-in, `nil` for NULL; the same address always yields the same Go
  pointer. `internal.GetJSPointer(obj)` maps it back. `NewUintptr` does the
  same for `uintptr` returns.
- **Structs in and out**: `internal.CloneObjectToJSStack(ptr)` (NULL for nil)
  and `internal.CopyJSToObject(obj, ptr)` convert between Go and wasm32 C
  layout. Size a stack slot with `internal.CSizeof[T]()`, never
  `unsafe.Sizeof` (Go layout ≠ wasm32 layout). Small structs passed by value
  in C (e.g. `SDL_Color`) are a pointer to a copy on wasm32: use
  `CloneObjectToJSStack(&v)`.
- **Slices / arrays returned by SDL**: `internal.ClonePtrSlice`,
  `PtrToSlice` and `ClonePtrStringSlice` are heap-aware on js (`PtrToSlice`
  returns a copy there, since heap memory can't be aliased from Go). That is
  why `LoadWAV_IO` and `GetKeyboardState` no longer need js-specific versions.
- **Scalars**: pass `float32`/`float64` **directly**, never `int32(x)`. That
  truncates; upstream shipped it in `iSetRenderScale` and `iRenderDebugText`,
  and we fixed both. 64-bit integers go in with `internal.NewBigInt` and come
  back with `internal.GetInt64`/`GetUint64` (`js.Value.Int()` panics on
  BigInt). `size_t` is `i32` on wasm32.
- **Out-params**: `internal.StackAlloc(n)` then `internal.GetValue(ptr, "i32"|"f32"|"*")`,
  between `StackSave`/`StackRestore`.
- **Byte buffers into the module**: `internal.CloneByteSliceToJSHeap`.
- **Callbacks**: `internal.NewCallback(sig, fn)` (Emscripten `addFunction`
  signature). JS callbacks must not block (see RunLoop).
- **HEAPU8 must be fetched fresh every use**: `internal.heapU8()` does this.
  Emscripten rebinds `HEAPU8` on memory growth.

After enabling a function, regenerate `COVERAGE.md` with `task coverage`.
Audit for float truncation:
`grep -n ':= int32(' */*_functions_js.go` and check the parameter types.

## Timestamps in the browser

Upstream's Dockerfile patches SDL's `src/timer/unix/SDL_systimer.c` so that
Emscripten builds use `CLOCK_MONOTONIC` rather than `CLOCK_MONOTONIC_RAW`.
Emscripten's WASI shim rejects ids > 3, and SDL then fell back to
`gettimeofday` = `Date.now()`, which quantized every SDL timestamp (ticks and
input events) to 1 ms. This fork used to patch `_emscripten_date_now` in
`sdl.js` instead; that patch is gone.

Measured after the merge (headless Chrome, 2026-12-12): N = 200 000
consecutive `sdl.TicksNS()` calls. The smallest and the median non-zero step
are both **5 µs** when the page is cross-origin isolated (`wasmsdl serve`
sends COOP/COEP; fork-only), and both **100 µs** without isolation (static
server). Go's `time.Now()` on js still has 1 ms resolution, so use SDL
timestamps for timing.

## Assets in the browser

There is no real filesystem, so path-based loaders won't work without Emscripten
FS preloading. The portable approach (works native and web) is `go:embed` the
bytes → `sdl.IOFromConstMem(bytes)` → `img.LoadTextureIO` / `ttf.OpenFontIO`.
`IOFromConstMem` already copies the bytes into the Emscripten heap.

## Verification examples

- `examples/wasmcheck` — 2D render path (points, primitives, render-target
  texture with modulation, out-param read-back).
- `examples/imgttf` — SDL3_image (runtime-generated PNG) and SDL3_ttf
  (embedded-font text), both via in-memory IOStreams.
- `examples/audio` — core SDL audio: builds a WAV in memory, decodes with
  `LoadWAV_IO`, queues PCM on click/keypress (browsers gate audio behind a
  user gesture).

The main downstream consumer is `~/00_git/goxpyriment`. It pins a tagged
release, `replace github.com/Zyko0/go-sdl3 => github.com/chrplr/go-sdl3-wasm
vX.Y.Z`, and vendors it. To test it against a local checkout without editing
it, point a scratch `go.work` at its modules and add a `replace` to this repo.
Mind the `go` line: since the upstream merge this module requires Go ≥ 1.26.5.
Its `hello_world` runs the full experiment-startup path — SDL/TTF init,
in-memory font loading, system/display info, text rendering — and renders in
the browser (verified 2026-07-13). Its `cmd/gen-wasm-exports` prints which
go-sdl3 calls it uses that are still stubbed here.

Verify in a browser (`go run ./cmd/wasmsdl serve ./examples/<x>`); each
remaining stub panics in the JS console with its symbol name, which tells you
what to un-stub next. Headless check: `google-chrome --headless=new
--use-gl=swiftshader --no-sandbox` (add
`--autoplay-policy=no-user-gesture-required` for audio), drive via CDP. Audio
liveness: `Module.SDL3.audioContext.state`; a track's
`MIX_GetTrackPlaybackPosition` advancing = real playback.

## Building / testing

- Native build: `go build ./...`
- Browser build check: `GOOS=js GOARCH=wasm go build ./...`
- Run an example natively: `go run ./examples/<name>`
- Run an example in the browser: `go run ./cmd/wasmsdl serve ./examples/<name>`
- `TODO.md` is gitignored (upstream convention) — don't try to commit it.

## Branch history note (2026-07)

`wasm-support` (Jun 21) and `wasm-render-fixes` (Jun 22) were parallel efforts
that independently fixed the same three core rendering bugs. `wasm-support`
additionally un-stubbed render/img/ttf/audio-stream bindings, added `LoadWAV_IO`
and `RenderGlyph_*`, and the verification examples; `wasm-render-fixes` added
the mixer bindings, fresh-HEAPU8, and NewObject NULL→nil. `wasm-support` was
merged into `wasm-render-fixes` on 2026-07-13; this file merges both branches'
notes.

## Upstream merge (2026-12)

Upstream `main` (`0cfbcf5`, Nov 29) was merged into `wasm-render-fixes`.
Upstream had independently rewritten the js layer: memory model, jsgen, all
bindings, minified `sdl.js`, the timestamp fix and the same RunLoop design.
Its implemented set was a strict superset of ours, so the bindings, internal
helpers, tools, `sdl.js` and `COVERAGE.md` were taken from upstream wholesale.

What remains fork-only:
- the COOP/COEP headers in `wasmsdl serve`
- `index.html`
- `sdl.WaitAnimationFrame` (`sdl/raf_js.go`)
- the three verification examples and their CI build lines
- the float-truncation fix in `iSetRenderScale` / `iRenderDebugText`
- these notes

Tags: the fork's `v0.1.2` predates this merge and collides with upstream's
`v0.1.2`; upstream is at `v0.1.4`, so the next fork tag should be ≥ `v0.1.5`.
