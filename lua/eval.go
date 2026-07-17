package luabpc

import (
	"fmt"

	lua "github.com/yuin/gopher-lua"
)

// EvalFile executes a Lua schema file and returns the CompiledLayout it
// produces.
//
// The script must end with a return statement whose value is the result of a
// layout:build() call. Any Lua runtime error or builder invariant violation
// is returned as a Go error with file and line information where available.
func EvalFile(path string) (*CompiledLayout, error) {
	L := lua.NewState()
	defer L.Close()

	// Preload the "bpc" module so `require("bpc")` works inside the script.
	L.PreloadModule("bpc", Loader)

	if err := L.DoFile(path); err != nil {
		return nil, fmt.Errorf("lua eval %q: %w", path, err)
	}

	// The top of the stack after DoFile is the script's return value.
	lv := L.Get(-1)
	ud, ok := lv.(*lua.LUserData)
	if !ok {
		return nil, fmt.Errorf(
			"schema %q must return layout:build() result, got %s",
			path, lv.Type(),
		)
	}
	cl, ok := ud.Value.(*CompiledLayout)
	if !ok {
		return nil, fmt.Errorf(
			"schema %q return value is not a CompiledLayout (got %T)",
			path, ud.Value,
		)
	}
	return cl, nil
}
