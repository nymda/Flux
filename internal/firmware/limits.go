package firmware

import (
	"fmt"
	"reflect"
	"strings"

	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/ast"
	"github.com/yuin/gopher-lua/parse"
)

func init() {
	// Larger numeric keys go into the hash part instead of allocating a
	// huge contiguous array for one sparse assignment.
	lua.MaxArrayIndex = 1024
}

func Compile(source string) (proto *lua.FunctionProto, err error) {
	defer func() {
		if v := recover(); v != nil {
			proto = nil
			err = fmt.Errorf("Lua: %v", v)
		}
	}()
	if len(source) > SourceLimit {
		return nil, fmt.Errorf("program exceeds %d bytes", SourceLimit)
	}
	tree, err := parse.Parse(strings.NewReader(source), "program")
	if err != nil {
		return nil, err
	}
	boundExpressions(reflect.ValueOf(tree), 0)
	return lua.Compile(tree, "program")
}

// An instruction limit alone cannot bound s = s .. s. Replace concatenation
// in the parsed tree (including nested function bodies) before compiling.
// The internal identifier cannot be spelled by Lua source.
const concatName = "@concat"

func boundExpressions(v reflect.Value, depth int) {
	if depth > 512 {
		panic("expression too deeply nested")
	}
	switch v.Kind() {
	case reflect.Interface:
		if !v.IsNil() {
			boundExpressions(v.Elem(), depth+1)
			if e, ok := v.Interface().(*ast.StringConcatOpExpr); ok {
				f := &ast.IdentExpr{Value: concatName}
				f.SetLine(e.Line())
				v.Set(reflect.ValueOf(&ast.FuncCallExpr{ExprBase: e.ExprBase, Func: f, Args: []ast.Expr{e.Lhs, e.Rhs}, AdjustRet: true}))
			}
		}
	case reflect.Pointer:
		if !v.IsNil() {
			boundExpressions(v.Elem(), depth+1)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			boundExpressions(v.Field(i), depth+1)
		}
	case reflect.Slice:
		for i := range v.Len() {
			boundExpressions(v.Index(i), depth+1)
		}
	}
}

func concat(l *lua.LState) int {
	a, b := l.CheckString(1), l.CheckString(2)
	if len(a)+len(b) > 4096 {
		l.RaiseError("string limit exceeded")
	}
	l.Push(lua.LString(a + b))
	return 1
}

// GopherLua's SetMx watches the entire Go process and calls os.Exit. Use a
// per-VM estimate of live Lua data instead, including cyclic tables, captured
// locals and the current call stack. This is a soft limit, not a Go heap cap.
func checkMemory(l *lua.LState) {
	left := 1 << 20
	seen := map[lua.LValue]bool{}
	var visit func(lua.LValue, int)
	visit = func(v lua.LValue, depth int) {
		left -= 32
		if depth > 128 || left < 0 {
			panic("MCU memory limit exceeded")
		}
		switch v := v.(type) {
		case lua.LString:
			left -= len(v)
		case *lua.LTable:
			if seen[v] {
				return
			}
			seen[v] = true
			left -= 128 + 16*v.Len()
			v.ForEach(func(k, x lua.LValue) { visit(k, depth+1); visit(x, depth+1) })
		case *lua.LFunction:
			if seen[v] || v.IsG {
				return
			}
			seen[v] = true
			for _, u := range v.Upvalues {
				if u != nil {
					visit(u.Value(), depth+1)
				}
			}
		}
	}
	visit(l.Get(lua.GlobalsIndex), 0)
	for level := range 64 {
		frame, ok := l.GetStack(level)
		if !ok {
			break
		}
		fn, _ := l.GetInfo("f", frame, lua.LNil)
		visit(fn, 0)
		for i := 1; ; i++ {
			name, v := l.GetLocal(frame, i)
			if name == "" {
				break
			}
			visit(v, 0)
		}
	}
}
