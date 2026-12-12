# wasmsdl

wasmsdl is a tool to build or serve an application built with go-sdl3 for wasm/js targets.

## Usage

```
Usage of wasmsdl:

	wasmsdl <command> [arguments]

Commands:

	build           build the application on disk
	build-archive   build the application and pack all files in an archive
	serve           serve the application on localhost:8080
```

## Function coverage (js/wasm)

The js/wasm bindings (`*_functions_js.go`) are maintained by [`cmd/jsgen`](../jsgen/)
(`task gen-js LIBRARY=<lib>`). It regenerates stubs and keeps every hand-written body.
The WASM/js column of [`COVERAGE.md`](../../COVERAGE.md) shows the state of each function:

- `panic("not implemented on js")`: a stub that still needs marshaling work.
- `panic("not supported on js: <reason>")`: the web build of SDL has no backend for it
  (threads, SDL_GPU, ...). These are listed in the `js_unsupported` map of
  `cmd/internal/assets/config/<lib>.json`.

To run a program in the browser:

1. Make sure your frame loop goes through `sdl.RunLoop`. A hand-written
   `for { PollEvent; Delay }` loop freezes the browser tab.
2. `go run ./cmd/wasmsdl serve ./path/to/your/app`, open the URL, and watch the JS console.
   A call to a stub panics with the offending symbol name.

`serve` sends COOP/COEP headers so that the page is cross-origin isolated. That gives
SDL timestamps the browser's full timer resolution (~5 µs instead of ~100 µs in Chrome).

`examples/wasmcheck`, `examples/imgttf` and `examples/audio` exercise the 2D render path,
SDL_image + SDL_ttf with in-memory assets, and audio playback.

## Credits

Heavily inspired from the more general purpose: https://github.com/hajimehoshi/wasmserve/