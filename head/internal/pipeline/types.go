package pipeline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// CanonJSON encodes v as compact canonical JSON without HTML escaping.
// Go's encoding/json sorts map keys lexicographically and uses no whitespace.
func CanonJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// NowUTC returns an RFC3339 UTC timestamp string.
func NowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// SHA256File computes the lowercase hex SHA-256 and byte size of a file.
func SHA256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// NewRestrictedLuaVM creates a gopher-lua LState with only safe stdlib libraries
// (base, table, string, math) — omitting os, io, debug, and package.
func NewRestrictedLuaVM() *lua.LState {
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	for _, pair := range []struct {
		name string
		fn   lua.LGFunction
	}{
		{lua.LoadLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
	} {
		L.Push(L.NewFunction(pair.fn))
		L.Push(lua.LString(pair.name))
		L.Call(1, 0)
	}
	// Remove dofile/loadfile/load from base so scripts cannot access filesystem.
	L.SetGlobal("dofile", lua.LNil)
	L.SetGlobal("loadfile", lua.LNil)
	return L
}

// LuaToGo converts a gopher-lua LValue into Go primitives (nil, bool, int64/float64, string, []any, map[string]any).
func LuaToGo(v lua.LValue) any {
	switch x := v.(type) {
	case *lua.LNilType:
		return nil
	case lua.LBool:
		return bool(x)
	case lua.LNumber:
		f := float64(x)
		if f == float64(int64(f)) {
			return int64(f)
		}
		return f
	case lua.LString:
		return string(x)
	case *lua.LTable:
		return luaTableToGo(x)
	default:
		return fmt.Sprint(v)
	}
}

func luaTableToGo(t *lua.LTable) any {
	n := t.Len()
	isArray := n > 0
	var count int
	hasNonArrayKey := false
	t.ForEach(func(k, _ lua.LValue) {
		count++
		if num, ok := k.(lua.LNumber); ok {
			idx := int(num)
			if float64(idx) != float64(num) || idx < 1 || idx > n {
				hasNonArrayKey = true
			}
		} else {
			hasNonArrayKey = true
		}
	})
	if count == 0 {
		return []any{}
	}
	if isArray && !hasNonArrayKey && count == n {
		arr := make([]any, n)
		for i := 1; i <= n; i++ {
			arr[i-1] = LuaToGo(t.RawGetInt(i))
		}
		return arr
	}
	m := make(map[string]any, count)
	t.ForEach(func(k, v lua.LValue) {
		var ks string
		switch kt := k.(type) {
		case lua.LString:
			ks = string(kt)
		case lua.LNumber:
			f := float64(kt)
			if f == float64(int64(f)) {
				ks = strconv.FormatInt(int64(f), 10)
			} else {
				ks = strconv.FormatFloat(f, 'f', -1, 64)
			}
		default:
			ks = kt.String()
		}
		m[ks] = LuaToGo(v)
	})
	return m
}
