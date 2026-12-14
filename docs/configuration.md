# Configuration

## Return type

Usually, the return type of expression is anything. But we can instruct type checker to verify the return type of the
expression.
For example, in filter expressions, we expect the return type to be a boolean.

```go
program, err := expr.Compile(code, expr.AsBool())
if err != nil {
    panic(err)
}

output, err := expr.Run(program, env)
if err != nil {
    panic(err)
}

ok := output.(bool) // It is safe to assert the output to bool, if the expression is type checked as bool.
```

If `code` variable for example returns a string, the compiler will return an error.

Expr has a few options to specify the return type:

- [expr.AsBool()](https://pkg.go.dev/github.com/expr-lang/expr#AsBool) - expects the return type to be a bool.
- [expr.AsInt()](https://pkg.go.dev/github.com/expr-lang/expr#AsInt) - expects the return type to be an int (float64,
  uint, int32, and other will be cast to int).
- [expr.AsInt64()](https://pkg.go.dev/github.com/expr-lang/expr#AsInt64) - expects the return type to be an int64 (
  float64, uint, int32, and other will be cast to int64).
- [expr.AsFloat64()](https://pkg.go.dev/github.com/expr-lang/expr#AsFloat64) - expects the return type to be a float64 (
  float32 will be cast to float64).
- [expr.AsAny()](https://pkg.go.dev/github.com/expr-lang/expr#AsAny) - expects the return type to be anything.
- [expr.AsKind(reflect.Kind)](https://pkg.go.dev/github.com/expr-lang/expr#AsKind) - expects the return type to be a
  specific kind. For an integer or float kind, any number is accepted and converted to that kind (floats are truncated
  for integer kinds). A value that does not fit in the kind, or is not a number, is a runtime error. A value that
  already has the kind, including a named type, is returned as is.

:::tip Warn on any
By default, type checker will accept any type, even if the return type is specified. Consider following examples:

```expr
let arr = [1, 2, 3]; arr[0]
```

The return type of the expression is `any`. Arrays created in Expr are of type `[]any`. The type checker will not return
an error if the return type is specified as `expr.AsInt()`. The output of the expression is `1`, which is an int, but the
type checker will not return an error.

But we can instruct the type checker to warn us if the return type is `any`. Use [`expr.WarnOnAny()`](https://pkg.go.dev/github.com/expr-lang/expr#WarnOnAny) to enable this behavior.

```go
program, err := expr.Compile(code, expr.AsInt(), expr.WarnOnAny())
```

The type checker will return an error if the return type is `any`. We need to modify the expression to return a specific
type.

```expr
let arr = [1, 2, 3]; int(arr[0])
```

When you specify a result type and enable `WarnOnAny()`, the checker also rejects a result it infers may be `nil`.
A fallback such as `find(ints, # > 5) ?? 0` supplies a result when there is no match. This also applies to
optional accesses such as `get(rows, 0)?.Count ?? 0`. A lookup that returns a typed nil pointer can also
produce `nil` when the expression dereferences it, for example with unary `+` or an explicit `reduce` seed.

The checker uses known array lengths, including fixed-size Go arrays passed through fields and locals.
Optional access recognizes a non-nil array literal bound to a local variable. With a known index into an
array literal, both `get` and direct indexing check the selected element for `nil`. The checker can also use
`get` with a known index to identify a fixed array within the literal. Index proofs recognize
integer literals and expressions up to eight levels deep using unary signs, `+`, `-`, `*`, and `%`. The `find`
variants recognize a literal `true` predicate on a known nonempty array. A fallback may still be required when
a slice's length depends on the environment or when a separate condition guards a lookup.
:::


## WithContext

Although the compiled program is guaranteed to be terminated, some user defined functions may not be. For example, if a
user defined function calls a remote service, we may want to pass a context to the function.

This is possible via the [`WithContext`](https://pkg.go.dev/github.com/expr-lang/expr#WithContext) option.

This option modifies function calls at compile time to include the context as the first argument (only if the function
signature accepts a context). For functions or methods supplied by the environment, pass the environment to
[`expr.Env`](https://pkg.go.dev/github.com/expr-lang/expr#Env) when compiling so their signatures are known. Supplying a
function only to `expr.Run` is too late: without its signature, the context argument is not inserted.

Functions registered with [`expr.Function`](https://pkg.go.dev/github.com/expr-lang/expr#Function) can instead provide
their signature through the optional typed function argument; they do not also need to be supplied through `expr.Env`.

```expr
customFunc(42)
// will be transformed to
customFunc(ctx, 42)
```

Function `expr.WithContext()` takes the name of context variable. The context variable must be defined in the environment.
Its value is read from the environment passed to `expr.Run`, so a different context can be used for each execution.

```go
env := map[string]any{
    "ctx": context.Background(),
    "customFunc": func(ctx context.Context, a int) int {
        return a
    },
}

program, err := expr.Compile(code, expr.Env(env), expr.WithContext("ctx"))
```

## ConstExpr

For some user defined functions, we may want to evaluate the expression at compile time. This is possible via the
[`ConstExpr`](https://pkg.go.dev/github.com/expr-lang/expr#ConstExpr) option. 

```go
func fib(n int) int {
    if n <= 1 {
        return n
    }
    return fib(n-1) + fib(n-2)
}

env := map[string]any{
    "fib": fib,
}

program, err := expr.Compile(`fib(10)`, expr.Env(env), expr.ConstExpr("fib"))
```

If all arguments of the function are constants, the function will be evaluated at compile time. The result of the function
will be used as a constant in the expression.

```expr
fib(10)    // will be transformed to 55 during the compilation
fib(12+12) // will be transformed to 267914296 during the compilation
fib(x)     // will **not** be transformed and will be evaluated at runtime
```

Functions defined with the [`Function`](./functions.md) option can be marked as constant expressions as well. `ConstExpr`
looks the function up when the option is applied, so pass it after the `Env` or `Function` option that defines it.

```go
program, err := expr.Compile(
    `fib(10)`,
    expr.Function("fib", func(params ...any) (any, error) {
        return fib(params[0].(int)), nil
    }, fib),
    expr.ConstExpr("fib"),
)
```

## Timezone

By default, the timezone is set to `time.Local`. We can change the timezone via the [`Timezone`](https://pkg.go.dev/github.com/expr-lang/expr#Timezone) option.

```go
program, err := expr.Compile(code, expr.Timezone(time.UTC))
```

The timezone is used for the following functions:
```expr
date("2024-11-23 12:00:00") // parses the date in the specified timezone
now() // returns the current time in the specified timezone
```
