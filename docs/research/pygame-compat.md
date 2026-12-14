# `pygame` compatibility research

Status: research input for Phase 11 P11.06. This note is not an implementation
claim and does not mark any pygame API supported. The binding boundary it
assumes is fixed by
[ADR-0015](../decisions/0015-native-extensions.md).

## Question

What does `import pygame` require from Scute, what can be supported honestly in
a staged subset, and what must remain explicit failures?

The short answer: upstream `pygame` is a Python package whose core types and
subsystems are compiled CPython C extensions over SDL2 and its satellite
libraries. Scute cannot load those extensions unmodified and must not pretend
to. A Scute-native `pygame` compatibility package must implement the documented
subset on top of Scute-native SDL2 bindings through the C-ABI FFI boundary in
ADR-0015. The rest of this note details the implications.

---

## 1. What `import pygame` actually is

### 1.1 Package layering

A pygame 2.x installation is a Python package directory containing both pure
Python modules and compiled CPython extension modules. The exact module split
varies by pygame release and build configuration; verify the pinned target
release rather than assuming a list. The representative layering is:

| Layer | Examples | Form in upstream pygame |
|-------|----------|-------------------------|
| Package entry and version | `pygame/__init__.py`, `pygame/version.py` | Pure Python; imports the compiled modules eagerly and re-exports top-level names such as `Rect`, `Surface`, `Color`, `display`, `event`, `draw`, `time`, `font`, `image`, `mixer`, `key`, `mouse`, `error` |
| Pure-Python helpers | `pygame/sprite.py`, `pygame/sysfont.py`, `pygame/pkgdata.py`, `pygame/cursors.py`, `pygame/surfarray.py` | Pure Python, but most depend on compiled types or data files |
| Core compiled types | `pygame.base`, `pygame.rect`, `pygame.surface`, `pygame.color`, `pygame.bufferproxy`, `pygame.mask`, `pygame.pixelarray`, `pygame.pixelcopy` | CPython extension modules exporting `PyTypeObject`s, module functions and constants |
| Subsystem compiled modules | `pygame.display`, `pygame.event`, `pygame.draw`, `pygame.time`, `pygame.font`, `pygame.image`, `pygame.mixer`, `pygame.mixer.music`, `pygame.key`, `pygame.mouse`, `pygame.joystick`, `pygame.transform`, `pygame.freetype`, `pygame.math` | CPython extension modules wrapping SDL2, SDL2_image, SDL2_ttf, SDL2_mixer or their own C code |
| Bundled data | e.g. default font data accessed through `pygame.font`/`pygame.pkgdata` | Files inside the package resources |

The entry module imports the compiled modules during normal package import, not
only when a specific subsystem is first used. Consequently, importing an
unmodified installed pygame wheel for even `pygame.Rect` or `pygame.Surface`
fails as soon as `pygame.base`/`pygame.rect`/`pygame.surface` is resolved: those
files are CPython extensions.

### 1.2 What the compiled modules expect from CPython

The upstream extension modules are not thin C libraries with a Python wrapper:
they are CPython modules. They rely on CPython's C-API and runtime layout,
including:

- `PyObject`, `PyTypeObject`, refcounts, GC headers and `tp_*` slots;
- `PyArg_ParseTuple`/`PyArg_ParseTupleAndKeywords` or vectorcall conventions;
- CPython exception objects and error indicators (`PyErr_SetString`, etc.);
- CPython's buffer protocol (`Py_buffer`, `bf_getbuffer`/`bf_releasebuffer`) for
  `Surface.get_buffer`, `PixelArray`, `frombuffer`/`tobytes` interop;
- `PyModuleDef`/`PyInit_*` module initialisation and CPython's per-version ABI;
- the GIL and CPython thread-state assumptions, including SDL callbacks that
  occasionally bounce back into Python C code;
- subclasses of built-in C types (for example `Surface`, `Rect`, `Color`,
  `Mask`, event objects) and descriptors.

None of this exists in Scute. A Scute value is a 64-bit tagged handle, not a
`PyObject*`; there is no CPython allocator, GIL, C-API or refcount protocol
([NATIVE.md](../NATIVE.md), [ARCHITECTURE.md](../ARCHITECTURE.md)). Loading those
binaries would require embedding CPython or implementing a CPython ABI shim,
both rejected by ADR-0015.

### 1.3 What pygame actually needs from SDL2

Below the Python/C layer, pygame is mostly a consumer of SDL2 and satellite
libraries:

- **SDL2 core:** video initialisation, software `SDL_Surface` pixel buffers and
  palettes/formats, `SDL_Rect`, blits/fills, clipping/blend modes, windows,
  renderers/textures, event queue, timers, hints and error strings;
- **SDL2_image:** decoding/encoding PNG/JPEG/GIF/WebP and similar formats;
- **SDL2_ttf:** loading TrueType fonts and rendering glyphs to surfaces;
- **SDL2_mixer:** audio devices, WAV/OGG/MP3 music and sound playback (if mixer
  is in scope).

These are ordinary C shared libraries with stable C ABIs. They can be called
through the FFI boundary in ADR-0015 without CPython.

---

## 2. A Scute-native pygame compatibility package

The only honest route in P11.06 is a **Scute-native `pygame` package** whose
Python-visible modules match the documented subset of pygame's API and whose
implementation calls SDL2 through Scute-native FFI bindings.

Rules for that package:

- It is a real implementation over real SDL2 calls, not empty modules, mocked
  surfaces or hard-coded fixture results.
- It does not import or load upstream pygame's `.so`/`.pyd` files. If those are
  all that is found for a module, the diagnostic is `IMP006`, not a fallback.
- It ships (or is installed) as a discoverable Scute package on the documented
  search path. P11.01/P11.06 must define its precedence so it does not silently
  shadow an unrelated installed CPython pygame without the user selecting it
  through the search path; conversely, when the Scute package is selected, its
  pure-Python wrappers must not accidentally import the CPython package beside
  it.
- It does not promise drop-in parity with upstream pygame. Every missing module
  or API and every unsupported operation must fail explicitly (normally
  `ImportError`/`AttributeError` for absent names, or a clear `pygame.error`/
  `NotImplementedError` for present-but-unsupported operations).
- Its supported surface and divergences are documented in
  [STDLIB.md](../STDLIB.md)/[COMPATIBILITY.md](../COMPATIBILITY.md) and tested
  when implemented, not before.

Some upstream pure-Python helpers (`sprite.py`, parts of `sysfont.py`) may be
reusable as reference or ported once the core types exist; whether to vendor
them or implement a subset in Scute's own package is a P11.06 licensing and
compatibility decision. They cannot be assumed to work unchanged: they depend
on CPython extension type behavior, keyword conventions, file I/O and other
standard-library modules that are themselves P11.03 work.

---

## 3. Runtime and compiler prerequisites

These must be scheduled in P11.01–P11.04 or P11.03 before or alongside P11.06.
They are not part of the pygame package itself.

### 3.1 Import machinery and package resources

- Search paths and package resolution from P11.01/P11.02: the Scute pygame
  package is a multi-module package with relative imports and submodules;
  installed pure-Python modules and package data must be reachable without
  host Python.
- `sys.path`, `sys.argv`, `sys.modules` (and a deterministic module cache) as
  needed by package code and programs; `sys.platform`/`os.name` values must
  match the target so platform branches in wrappers behave predictably.
- Resource loading for the bundled default font and any package data. Prefer
  compiling the font bytes into the artifact or opening the documented package
  file path through P11.03 file I/O; using `pkg_resources` or host CPython
  importlib machinery is not acceptable.
- Standard-library coverage used by pygame wrappers and typical game scripts:
  `os.environ`, `os.path`, `io.open`/binary file reads, `sys`, `time`,
  `math`, `collections`, `enum`/`abc`/`typing` where wrappers require them,
  `json` extensions if needed, and error types. Missing modules must fail as
  diagnostics, not be stubbed.

### 3.2 Files, environment and sources

- Opening files in binary mode and reading/writing bytes for `image.load`,
  `image.save`, `font.Font(path, ...)`, and `mixer.music.load`. Also enough
  path handling to resolve relative paths and package data on all supported
  targets (paths on Windows use backslashes/drive letters).
- Environment variables such as `SDL_VIDEODRIVER=dummy`,
  `SDL_AUDIODRIVER=dummy` and `SDL_VIDEO_X11_VISUALID` for headless CI.
  `os.environ` mutation or a process-environment primitive must set them
  before `SDL_Init`; bindings should not assume the caller's shell set them.
- A monotonic high-resolution clock and sleep primitive for event-loop timing;
  current `time.perf_counter`/`monotonic` are wall-clock aliases and
  `time.sleep` is absent ([STDLIB.md](../STDLIB.md)). SDL's own
  `SDL_GetPerformanceCounter`/`SDL_Delay` can back pygame timing through FFI,
  but Scute's `time` module should also become honest.

### 3.3 Bytes, bytearray and buffer interop

- `bytes` and `bytearray` values for image data, pixel buffers, font data and
  `event.unicode`/text handling. The language table lists bytes/bytearray
  support, but the native runtime must expose and test the operations pygame
  wrappers use (indexing, slicing, mutation, concatenation, conversions) and
  keep `bytearray` pointers stable while native calls run.
- A narrow contiguous buffer seam from ADR-0015: read-only `bytes` input,
  writable `bytearray` input/out buffers, and binding-owned native buffers
  (surface pixel spans, event buffers). No silent copies where the API is
  explicitly in-place; temporary aligned copies are copied back only for
  declared out parameters.
- Full Python `memoryview`/buffer-protocol style views are not required for
  the first subset unless a chosen pygame API needs them; if
  `Surface.get_buffer()`/`PixelArray`/`surfarray` are deferred, say so
  explicitly. `numpy`/`surfarray` are separate extension dependencies and are
  out of scope initially.
- `struct`-style packing is not required in the core subset if the FFI layer
  marshals `SDL_Rect`, `SDL_Event`, `SDL_Color` and similar structs directly
  from binding declarations. If pure-Python pygame helpers import `struct`,
  either implement the needed subset in P11.03 or keep those helpers out of the
  compatibility package.

### 3.4 SDL2 FFI binding declarations

The binding layer needs declarations for the SDL2 functions used, with
per-target library names and the types from ADR-0015. The bindings must own
error translation (`SDL_GetError` → `pygame.error`) and must not expose raw
pointers to user code except as wrappers.

Representative core SDL2 calls by area (not an exhaustive binding list):

| Area | Representative SDL2 API |
|------|--------------------------|
| Init/lifecycle/errors | `SDL_Init`, `SDL_InitSubSystem`, `SDL_Quit`, `SDL_QuitSubSystem`, `SDL_WasInit`, `SDL_GetError`, `SDL_ClearError`, `SDL_SetHint` |
| Surfaces/pixels | `SDL_CreateRGBSurfaceWithFormat`, `SDL_FreeSurface`, `SDL_FillRect`, `SDL_BlitSurface`, `SDL_LockSurface`, `SDL_UnlockSurface`, `SDL_MapRGB`/`SDL_MapRGBA`, `SDL_ConvertSurfaceFormat`, `SDL_SetSurfaceBlendMode`, `SDL_SetColorKey`, `SDL_SetSurfaceClipRect`, `SDL_GetSurfaceClipRect` |
| Windows/display/renderer | `SDL_CreateWindow`, `SDL_DestroyWindow`, `SDL_GetWindowSurface`, `SDL_UpdateWindowSurface`, `SDL_GetWindowFlags`, `SDL_SetWindowTitle`, `SDL_CreateRenderer`, `SDL_DestroyRenderer`, `SDL_SetRenderDrawColor`, `SDL_RenderClear`, `SDL_RenderPresent`, `SDL_CreateTextureFromSurface`, `SDL_RenderCopy`, `SDL_RenderReadPixels` |
| Events/input | `SDL_PollEvent`, `SDL_WaitEvent`, `SDL_WaitEventTimeout`, `SDL_PushEvent`, `SDL_SetEventEnabled`/`SDL_EventState`, `SDL_StartTextInput` maybe later |
| Timing | `SDL_GetTicks`, `SDL_GetPerformanceCounter`, `SDL_GetPerformanceFrequency`, `SDL_Delay` |
| SDL2_image | `IMG_Init`, `IMG_Quit`, `IMG_Load_RW`, `IMG_Load`, `IMG_SavePNG_RW`, `SDL_RWFromFile`, `SDL_RWFromConstMem`, `SDL_RWclose` |
| SDL2_ttf | `TTF_Init`, `TTF_Quit`, `TTF_OpenFontRW`, `TTF_CloseFont`, `TTF_RenderUTF8_Blended`, `TTF_SizeUTF8`, `TTF_FontHeight`, `TTF_FontLineSkip` |
| SDL2_mixer | `Mix_OpenAudio`, `Mix_CloseAudio`, `Mix_LoadWAV_RW`, `Mix_LoadMUS_RW`, `Mix_FreeChunk`, `Mix_FreeMusic`, `Mix_PlayChannel`, `Mix_FadeOutChannel`, `Mix_Volume`, `Mix_Playing`, `Mix_HaltChannel`, `Mix_HaltMusic` |

`SDL_Event` is a union with many member structs; ADR-0015's initial struct
support should allocate a correctly sized/aligned opaque byte or integer buffer
and use declared field offsets (or a generated field-access binding) rather
than trying to map a Python object directly onto a union. `SDL_PollEvent` writes
through a pointer; it returns an integer indicating whether an event was
popped.

SDL2 uses `SDL_Window`/`SDL_Surface`/`SDL_Renderer`/font/audio handles as
opaque pointers. The bindings wrap them in native resource objects with
explicit destroy operations and must check null returns plus `SDL_GetError`.

### 3.5 Surface/Rect representation and memory

- `pygame.Rect` maps naturally to a Python wrapper holding four `Sint32`
  values, with `x`, `y`, `width`, `height` mutable attributes, tuple/list
  conversion, indexing, iteration, comparisons and operations (`move`,
  `inflate`, `clamp`, `union`, `intersect`, `colliderect`, `collidepoint`,
  etc.). Upstream pygame inherits some behavior from CPython C types; the
  Scute class can be a normal Scute class whose values are converted to
  `SDL_Rect` at the FFI call boundary. This is a documented Python-level
  compatibility choice, not a CPython C-type identity claim.
- `pygame.Color` similarly wraps RGBA components plus named-color handling;
  color interpretation in `pygame.draw`/`Surface.fill` should match pygame's
  color-to-pixel conversion (including alpha/colorkey rules).
- `pygame.Surface` wraps an owned `SDL_Surface*` (or a display-owned surface
  borrowed from the window). It must expose size/width/height/depth/flags/
  masks/pitch/alpha/colorkey/blend-mode operations and pixel access without
  allowing dangling pointers after free/quit. Software surfaces created with
  `SDL_CreateRGBSurfaceWithFormat` are the initial target so pixel formats are
  explicit and headless works. `Surface` objects are explicitly freed or
  cleaned up by `pygame.quit()`; until Scute has finalization, forgetting to
  close a Surface leaks native memory but must not double-free.
- `SDL_Rect` clipping/cropping semantics and surface format conversions are
  binding-level operations; don't expose SDL flag integers with inconsistent
  meanings across pygame versions. Export the pygame constants subset from a
  declared native constants module.

### 3.6 Display, event loop and timing

- Headless path first: `SDL_Init(SDL_INIT_VIDEO)` with the dummy video driver
  must allow `pygame.display.init()`, `set_mode((w, h))`, `set_caption`,
  `flip`/`update`, `get_surface`, `quit` without a display server. The display
  surface returned by `set_mode` must be usable with the same Surface wrapper.
- Windowed path later: real SDL2 video driver and window/renderer creation;
  must run `SDL_PollEvent`/`SDL_PumpEvents` on the main thread as required by
  platform windowing. Hardware-accelerated rendering and exact pixel parity
  with GPUs are not promised.
- Events: `pygame.event.get`, `poll`, `pump`, `peek`, `clear`, `post`, `Event`
  class and the core event type constants. Event objects need attribute access
  by type (key/mod/unicode/scancode for `KEYDOWN`/`KEYUP`; pos/rel/buttons for
  mouse; size/gain/focused/data1/data2 for window; etc.) and equality/repr
  suitable for tests. Headless tests inject events via `event.post`/
  `SDL_PushEvent` and assert deterministic ordering and fields; unsupported
  event types fail explicitly rather than exposing uninitialized union bytes.
- Timing: `pygame.time.get_ticks`, `delay`, `wait`, and `Clock` with
  `tick`, `tick_busy_loop`, `get_time`, `get_rawtime`, `get_fps`.
  `Clock.tick(framerate)` semantics (sleeping/busy-waiting to cap frame rate)
  need not busy-spin identically to CPython, but must not sleep backwards and
  must report elapsed time; tests use bounded tolerances, never exact
  wall-clock assertions.
- `pygame.init()`/`quit()`/`get_init()` orchestrate subsystem init/quit (video,
  font, mixer where enabled) and must be idempotent per pygame semantics.
  Quitting must release native resources created by the package without
  invoking Python code from foreign threads.

### 3.7 Drawing, image and font

- `pygame.draw` on a software `Surface` cannot simply call one SDL2 primitive
  for every shape: SDL2 provides fills/blits on surfaces, while pygame's
  `draw.rect`/`line`/`circle`/`ellipse`/`polygon` have particular clipping,
  width and pixel rules. The implementation must either rasterise through the
  locked surface buffer with matching semantics or use renderer primitives
  where the surface is a render target and verify parity. Drawing functions
  should reject unsupported flags/keyword forms explicitly.
- `pygame.image`: start with format-independent path/bytes loading through
  SDL2_image (or SDL2 BMP for a minimal core), surfaces with alpha/palette
  handling, `load`, `save`, `tobytes`, `frombytes` and `get_extended` only as
  implemented. File-object inputs need `SDL_RWops` and P11.03 file I/O; they
  can be staged after path/bytes loading. Malformed images raise `pygame.error`
  with a clear message from SDL2_image.
- `pygame.font`: needs `TTF_Init`/`TTF_Quit`, default font data or a
  caller-supplied path, `Font`/`SysFont` (system font discovery is
  platform-specific and should be deferred or scoped), `render` returning a
  Surface, sizing/metrics, antialias control and `pygame.error` on missing
  fonts. Glyph rasterisation comes from SDL2_ttf/FreeType; bit-exact pixels can
  vary with library versions, so tests must account for that.

### 3.8 Mixer boundary

`pygame.mixer`/`mixer.music` exercise SDL2_mixer's audio device, internal
threads and callbacks. In the initial subset the only defensible path is
explicit synchronous device lifecycle and file/memory track loading with
`SDL_AUDIODRIVER=dummy` for CI, and no Python callbacks from audio threads.
Real hardware audio playback, streaming/custom callbacks, effect/recording
fidelity and device enumeration timing are out of scope unless explicitly
implemented and validated. If mixer cannot be delivered honestly in P11.06,
the module should fail with an explicit unsupported diagnostic rather than an
empty stub.

---

## 4. Suggested staged subset for P11.06

Each stage should be independently testable and leave unsupported APIs
explicit. A stage is done only with tests, docs and differential evidence for
its supported surface.

### Stage 0 — Prerequisites and FFI

- P11.01/P11.02 search paths, package loading and module cache; P11.03
  file/environment/monotonic-time prerequisites (at least binary file reads,
  `os.environ`, `os.path` basics, `sys.argv`/`platform`);
- P11.04 FFI loader/marshaller seam and the SDL2 binding declarations for the
  Stage 1 calls; `IMP006` diagnostics for upstream pygame extension modules;
- a build that succeeds without SDL2 installed (dynamic loading) and a run that
  fails with an explicit `ImportError` including the loader message when SDL2
  is missing.

### Stage 1 — Package entry, headless core types

- Scute `pygame` package entry with version/constants and explicit subset;
- `pygame.init()`, `pygame.quit()`, `pygame.get_init()`, `pygame.error`;
- `pygame.Rect` wrapper and documented geometry/attribute operations;
- `pygame.Color` wrapper (core RGBA/name subset);
- `pygame.Surface` software surfaces: construction, `fill`, `blit`, `copy`,
  `convert`/`convert_alpha` as scoped, `get_at`/`set_at`, `get_size`,
  `get_width`/`get_height`, `get_rect`, `get_flags`, `get_bitsize`,
  `get_pitch`, `get_masks`, colorkey/alpha/blend-mode basics, clip basics;
- `pygame.display.init/quit/get_init/set_mode` under the dummy driver,
  `get_surface`, `set_caption`, `flip`/`update`;
- bytes/bytearray pixel and image-buffer conversions needed by tests
  (`Surface` construction/frombuffer only if included in scope).

Exit evidence: headless script creates a Surface, draws through pixel/fill/blit
calls, reads pixels, checks metadata, exits cleanly; output matches CPython
pygame with `SDL_VIDEODRIVER=dummy` for the tested operations.

### Stage 2 — Draw, events and time

- `pygame.draw`: `rect`, `line`, `lines`/`aaline` if scoped, `circle`,
  `ellipse`, `polygon`, `arc`/`aarcircle` only when implemented with matching
  semantics; pixel comparisons against pinned CPython pygame; explicit errors
  for unsupported shapes/keywords;
- `pygame.event.get/poll/pump/peek/clear/post`, `Event` constructor and core
  event type/attribute subset; deterministic headless injection tests;
- `pygame.time.get_ticks/delay/wait`, `Clock` tick/framerate/get_time/
  get_rawtime/get_fps with tolerance-based timing tests;
- `pygame.key`/`pygame.mouse` constants as needed by event tests; no real input
  device claims on headless drivers.

### Stage 3 — Image and font

- `pygame.image.load/save` for supported formats through SDL2_image, plus
  BMP-only fallback if SDL2_image binding is staged separately; bytes/path
  round-trip tests; explicit error on unsupported/corrupt formats;
- `pygame.font.init/quit/get_init`, `Font` (path or embedded default data),
  `Font.render`, `size`, `get_height`/`get_linesize`/`get_ascent`/`get_descent`,
  `pygame.font.get_default_font`; `SysFont` only if platform font discovery is
  implemented and tested, otherwise explicit absence/error;
- pixel-digest tests with pinned FreeType/SDL2_ttf; document version-dependent
  rasterisation differences.

### Stage 4 — Windowed display and real event loop

- Real SDL2 window/renderer path on platforms with a desktop/display in CI
  (or smoke tests where CI has no display); `display.set_mode` flags,
  window title/icon as scoped, `event` for real window/input events, `key`/
  `mouse` query functions if implemented; `transform` only if included;
- main-thread event pumping and quit handling; verify a short script can open a
  window, pump events and exit cleanly; exact visual/GPU behavior not claimed
  headless.

### Stage 5 — Optional satellite scope

- `pygame.mixer` with dummy audio driver first, real hardware only when a
  target runner has an audio device and the lifecycle is verified;
- `pygame.mixer.music`, `pygame.image` extended formats, `pygame.transform`,
  `pygame.sprite`, `pygame.mask`, `pygame.freetype`, `pygame.math` (Vector2/3)
  only as separately documented subsets;
- `pygame.surfarray`/`numpy`, `pygame.gfxdraw`, joystick/gamepad, camera,
  movie, scrap/clipboard, MIDI, and any other extension-backed subsystem remain
  explicit unsupported boundaries unless a later package schedules them.

No stage may ship placeholder functions that accept calls and return
plausible-looking wrong values. A module that is not implemented must fail to
import with an explicit diagnostic; within an implemented module, an absent
attribute should fail normally (`AttributeError`) and an unimplemented
operation should raise a clear error documenting the boundary.

---

## 5. Explicit unsupported boundaries

- Loading upstream pygame's CPython extension binaries (`.so`/`.pyd`), or any
  CPython C-API extension module, unmodified. Static imports produce `IMP006`;
  dynamic resolution raises `ImportError` carrying the same reason.
- CPython C-API compatibility, `ctypes`, `cffi`, arbitrary third-party C
  extensions, `numpy` and `surfarray`.
- Python callbacks invoked from SDL2/audio/video threads or arbitrary
  foreign-thread re-entry; audio effect callbacks that call Python code.
- Hardware/GPU rendering parity, display-driver-specific pixel output, and
  bit-identical font rasterisation across FreeType/SDL2_ttf versions.
- Platform features not backed by the target SDL2 build: real audio hardware
  in headless CI, joystick/gamepad devices, camera, MIDI, movie playback,
  clipboard/scrap, IME/complex input, multiple monitors/display modes beyond
  the implemented subset.
- CPython exception/type identity or introspection details (for example
  C-level `isinstance` subclass relationships copied from pygame's C types);
  Scute wrappers are ordinary Scute classes with Python-observable behavior.
- Automatic native-resource reclamation via refcounting or `__del__`. Until
  Scute has a memory/finalizer design, lifetimes are explicit and documented;
  process exit is the backstop, not a compatibility promise.
- Cross-compiled FFI executables run only where the target SDL2/satellite
  shared libraries and loader are present. `scute check` and builds do not
  require SDL2; execution does. Host execution validation is per platform;
  cross targets require target-side runtime provisioning (see
  [ADR-0014](../decisions/0014-cross-compilation.md) and
  [ADR-0015](../decisions/0015-native-extensions.md)).

---

## 6. Testing and differential strategy

### 6.1 Reference environment

- Pin CPython 3.12 and a specific pygame 2.x release plus pinned SDL2/
  SDL2_image/SDL2_ttf/SDL2_mixer versions in CI. Record exact versions in test
  logs because rendering, image codec and font metrics can vary.
- Run both Scute and CPython with `SDL_VIDEODRIVER=dummy` and
  `SDL_AUDIODRIVER=dummy` for deterministic headless tests. Avoid display
  servers and audio devices in the conformance path.
- Build Scute executables on the same target platform; runtime shared
  libraries must be discoverable through the documented library roots.

### 6.2 Layers of evidence

1. **FFI unit tests:** marshalling for every supported type (signed/unsigned
   widths, bool, float/double, pointers/null, strings/invalid UTF-8, structs
   by value and pointer, buffers in/out, alignment/scratch copy-back,
   ownership/double-close); loader tests for missing library, wrong arch,
   missing symbol, symbol cache and error strings. A small test shared library
   built in tests can exercise the FFI seam without SDL2; it is test
   infrastructure, not a shipped fake.
2. **Language/stdlib tests:** `IMP006` for an extension-only module versus
   `IMP001` for a genuinely absent module; `os.environ`/file/time/buffer
   prerequisites; explicit failure when an installed upstream pygame extension
   is the only candidate.
3. **Binding/API tests in Scute:** Rect geometry, Surface metadata/pixels,
   draw pixel results, event field extraction from injected events, Clock
   elapsed/rate bounds, image decode/encode round trips, font metrics and
   render surface dimensions. Compare against CPython using deterministic
   stdout (numbers, names, booleans, pixel digests).
4. **Differential fixture strategy:** fixtures under the conformance harness
   that print deterministic observations (for example FNV/CRC-style hash of
   pixel bytes, sorted attribute values and `repr` for the documented subset).
   Avoid printing wall-clock/frame-rate values; assert relational bounds in
   Scute-side unit tests instead. For draw and image tests, compare pixel
   buffers rather than screenshots; where algorithms intentionally differ
   (font rasterisation across library versions, window/GPU rendering), record a
   documented divergence or limit the differential assertion to dimensions/
   metadata and assert deterministic properties separately.
5. **Integration smoke program:** a headless `import pygame` script that
   initialises the dummy display, creates a Surface, draws, blits, reads
   pixels, processes pushed events, renders text if font is in scope, calls
   `pygame.quit()` and exits 0; also a negative test where SDL2 is unavailable
   and the failure is an explicit loader error, and a negative test with
   upstream pygame extension files present yielding `IMP006`.
6. **Platform coverage:** start with host-validated targets (at least
   macOS/arm64 and Linux/amd64 in CI), then expand as SDL2 runtime provisioning
   is validated on each runner. Cross-target builds test executable headers and
   absence of host probing; execution requires target libraries and is not
   claimed without a matching runner/emulator.

### 6.3 Determinism and timing

- No sleeps or wall-clock-dependent output in differential fixtures.
- Event tests post known events and consume them in FIFO order; clear queues
  between tests through `pygame.event.clear()`/`quit()`.
- Clock tests assert elapsed time is within a tolerance or `>=` a threshold;
  never assert exact milliseconds or scheduler fairness.
- Pixel tests use software surfaces with fixed format/masks and fixed draw
  coordinates; avoid window-system surfaces and GPU renderers for digest
  comparisons.
- Font/image tests pin library versions or compare only metadata/properties
  when a version-dependent byte output is unavoidable; state the policy in the
  test notes rather than hiding nondeterminism.

---

## 7. Risks and open questions for P11.06

- **Scope creep:** pygame's API surface is large. The compatibility package
  must define the subset before implementing and fail explicitly elsewhere;
  `pygame.sprite`, `surfarray`, mixer and windowed rendering are easy places to
  overclaim.
- **Buffer and lifetime semantics:** without refcounting/GC, `Surface`
  lifetime, borrowed pixel views and `pygame.quit()` must be designed
  carefully; a view must never outlive its backing surface.
- **SDL2 availability and version spread:** host systems ship different SDL2
  and satellite library versions, and macOS may use frameworks or Homebrew
  paths. Binding candidate names and version checks must be tested; missing
  libraries must report the loader message.
- **Cross-compilation:** dynamic loading keeps the build free of SDL2 link
  flags, but loader metadata and target shared libraries still need
  provisioning; the SDK-free cross guarantee from ADR-0014 applies only to
  non-FFI executables.
- **Audio/threading:** SDL2_mixer's callback architecture needs careful
  separation to avoid foreign-thread Python callbacks; deferring mixer is
  preferable to unsafe or fake audio support.
- **Pure-Python pygame reuse:** upstream `sprite.py`/`sysfont.py` depend on
  CPython extension behavior and stdlib APIs; porting or writing Scute-native
  equivalents may be simpler than vendoring, but must be decided before
  claiming those modules.
- **Documentation placement:** when implementation lands, update
  [STDLIB.md](../STDLIB.md), [LANGUAGE_SUPPORT.md](../LANGUAGE_SUPPORT.md),
  [COMPATIBILITY.md](../COMPATIBILITY.md) and the Phase 11 roadmap per the
  project's definition of done; this research note does not update status.

## References

- [ADR-0015: native extensions via a target-C-ABI FFI binding layer](../decisions/0015-native-extensions.md)
- [ADR-0007: native code generation](../decisions/0007-native-codegen.md)
- [ADR-0014: cross-compilation](../decisions/0014-cross-compilation.md)
- [Native ABI](../NATIVE.md)
- [Architecture](../ARCHITECTURE.md)
- [Standard library](../STDLIB.md)
- [Compatibility and deliberate divergences](../COMPATIBILITY.md)
- [Roadmap](../../ROADMAP.md) — Phase 11, P11.03/P11.04/P11.06
- [pygame](https://www.pygame.org/) — upstream package and documentation
- [SDL2](https://www.libsdl.org/) — video, events, surface and threading APIs
