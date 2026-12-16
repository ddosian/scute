package native

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/stdlib"
)

func TestFFIBindingDeclarationsValidate(t *testing.T) {
	t.Parallel()
	if err := validateFFIBindings(ffiBindings()); err != nil {
		t.Fatalf("shipped FFI bindings do not validate: %v", err)
	}
}

func TestFFIRejectsUnsupportedTypesExplicitly(t *testing.T) {
	t.Parallel()
	base := func() ffiBinding {
		return ffiBinding{
			Module:         "_test",
			LogicalLibrary: "TestLib",
			Candidates: map[string][]string{
				"darwin":  {"libtest.dylib"},
				"linux":   {"libtest.so"},
				"windows": {"test.dll"},
			},
			Structs: map[string]ffiStruct{},
		}
	}
	cases := []struct {
		name string
		typ  ffiType
		want string
	}{
		{"variadic", ffiType{kind: ffiVariadic}, "variadic"},
		{"callback", ffiType{kind: ffiCallback}, "callback"},
		{"union", ffiType{kind: ffiUnion}, "union"},
		{"bitfield", ffiType{kind: ffiBitfield}, "bitfield"},
		{"complex", ffiType{kind: ffiComplex}, "complex"},
		{"long double", ffiType{kind: ffiLongDouble}, "long double"},
		{"vector", ffiType{kind: ffiVector}, "vector"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run("param "+tc.name, func(t *testing.T) {
			t.Parallel()
			b := base()
			b.Funcs = []ffiFunc{{
				Name:   "f",
				Ret:    ffiVoidType(),
				Params: []ffiParam{{Name: "arg", Type: tc.typ}},
			}}
			err := validateFFIBindings([]ffiBinding{b})
			if err == nil {
				t.Fatalf("binding with %s parameter validated", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "not supported") {
				t.Fatalf("error = %q, want %q not supported", err, tc.want)
			}
		})
		t.Run("return "+tc.name, func(t *testing.T) {
			t.Parallel()
			b := base()
			b.Funcs = []ffiFunc{{Name: "f", Ret: tc.typ}}
			err := validateFFIBindings([]ffiBinding{b})
			if err == nil {
				t.Fatalf("binding with %s return validated", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "not supported") {
				t.Fatalf("error = %q, want %q not supported", err, tc.want)
			}
		})
	}
}

func TestFFIRejectsMalformedDeclarations(t *testing.T) {
	t.Parallel()
	valid := func() ffiBinding {
		return ffiBinding{
			Module:         "_test",
			LogicalLibrary: "TestLib",
			Candidates: map[string][]string{
				"darwin":  {"libtest.dylib"},
				"linux":   {"libtest.so"},
				"windows": {"test.dll"},
			},
			Structs: map[string]ffiStruct{},
			Funcs:   []ffiFunc{{Name: "f", Ret: ffiVoidType()}},
		}
	}
	cases := []struct {
		name   string
		mutate func(*ffiBinding)
		want   string
	}{
		{"empty module", func(b *ffiBinding) { b.Module = "" }, "module"},
		{"missing library", func(b *ffiBinding) { b.LogicalLibrary = "" }, "logical library"},
		{"missing target candidates", func(b *ffiBinding) { delete(b.Candidates, "linux") }, "no library candidates"},
		{"candidate path separator", func(b *ffiBinding) { b.Candidates["darwin"] = []string{"../libtest.dylib"} }, "plain library name"},
		{"duplicate function", func(b *ffiBinding) { b.Funcs = append(b.Funcs, ffiFunc{Name: "f", Ret: ffiVoidType()}) }, "declares function"},
		{"unknown struct pointer", func(b *ffiBinding) {
			b.Funcs = []ffiFunc{{Name: "f", Ret: ffiVoidType(), Params: []ffiParam{{Name: "p", Type: ffiStructPtrType("Missing", false)}}}}
		}, "unknown struct"},
		{"pointer return to struct", func(b *ffiBinding) {
			b.Funcs = []ffiFunc{{Name: "f", Ret: ffiStructPtrType("R", false)}}
		}, "not supported"},
		{"nested struct field", func(b *ffiBinding) {
			b.Structs = map[string]ffiStruct{"R": {Name: "R", Fields: []ffiStructField{{Name: "inner", Type: ffiType{kind: ffiStructVal, structName: "R"}}}}}
		}, "not supported"},
		{"padding outside struct", func(b *ffiBinding) {
			b.Funcs = []ffiFunc{{Name: "f", Ret: ffiVoidType(), Params: []ffiParam{{Name: "pad", Type: ffiType{kind: ffiPad, pad: 4}}}}}
		}, "padding"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := valid()
			tc.mutate(&b)
			err := validateFFIBindings([]ffiBinding{b})
			if err == nil {
				t.Fatalf("malformed declaration validated")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err, tc.want)
			}
		})
	}
}

func TestFFIStructLayoutsMatchSDL(t *testing.T) {
	t.Parallel()
	b := sdl2Binding()
	rect, err := b.Structs["SDL_Rect"].layout()
	if err != nil {
		t.Fatalf("SDL_Rect layout: %v", err)
	}
	if rect.Size != 16 || rect.Align != 4 || len(rect.Offsets) != 4 {
		t.Fatalf("SDL_Rect layout = %+v, want size 16 align 4 fields at 0,4,8,12", rect)
	}
	color, err := b.Structs["SDL_Color"].layout()
	if err != nil {
		t.Fatalf("SDL_Color layout: %v", err)
	}
	if color.Size != 4 || color.Align != 1 {
		t.Fatalf("SDL_Color layout = %+v, want size 4 align 1", color)
	}
}

func TestSDL2BindingMatchesStdlibRegistry(t *testing.T) {
	t.Parallel()
	mod, ok := stdlib.Lookup("_sdl2")
	if !ok {
		t.Fatal("_sdl2 is not registered in internal/stdlib")
	}
	if !mod.RequiresFFI {
		t.Fatal("_sdl2 module is not marked RequiresFFI")
	}
	var want []string
	b := sdl2Binding()
	for _, fn := range b.exportedFuncs() {
		want = append(want, fn.Name)
	}
	want = append(want, sdlHelperNames()...)
	for _, name := range want {
		if _, ok := mod.Entry(name); !ok {
			t.Errorf("_sdl2 registry is missing exported binding %q", name)
		}
	}
	allowed := map[string]bool{"__name__": true, "__doc__": true, "SDL_PIXELFORMAT_RGBA32": true}
	for _, name := range want {
		allowed[name] = true
	}
	for _, entry := range mod.Entries {
		if !allowed[entry.Name] {
			t.Errorf("_sdl2 registry exports %q which has no binding implementation", entry.Name)
		}
	}
}

func TestFFILoaderSupportAssetsDeclareLoaderSymbols(t *testing.T) {
	t.Parallel()
	tbd, err := nativeAssets.ReadFile("support/libSystem.tbd")
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range []string{"_dlopen", "_dlsym", "_dlerror"} {
		if !strings.Contains(string(tbd), symbol) {
			t.Errorf("libSystem.tbd stub is missing %s", symbol)
		}
	}
	for _, asset := range []string{"support/kernel32_amd64.lib", "support/kernel32_arm64.lib"} {
		lib, err := nativeAssets.ReadFile(asset)
		if err != nil {
			t.Fatal(err)
		}
		for _, symbol := range []string{"LoadLibraryExW", "GetProcAddress", "FreeLibrary", "MultiByteToWideChar", "GetLastError"} {
			if !strings.Contains(string(lib), symbol) {
				t.Errorf("%s import library is missing %s", asset, symbol)
			}
		}
	}
}
