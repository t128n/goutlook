package types

// Result mirrors the Result<T, McpError> type used throughout the TypeScript runtime.
type Result[T any] struct {
	OK    bool
	Value T
	Err   *McpError
}

func Ok[T any](value T) Result[T] {
	return Result[T]{OK: true, Value: value}
}

func Err[T any](err *McpError) Result[T] {
	return Result[T]{OK: false, Err: err}
}

func (r Result[T]) IsOk() bool { return r.OK }
