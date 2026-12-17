package execution

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Stable error codes shared by the Go API and the npm bulk path.
const (
	CodeUnknownNativePlugin      = "UNKNOWN_NATIVE_PLUGIN"
	CodePluginVersionMismatch    = "PLUGIN_VERSION_MISMATCH"
	CodeInvalidPluginOptions     = "INVALID_PLUGIN_OPTIONS"
	CodeUnsupportedExecutionMode = "UNSUPPORTED_EXECUTION_MODE"
	CodeUnsupportedCapability    = "UNSUPPORTED_CAPABILITY"
	CodeUntrackedNativeMutation  = "UNTRACKED_NATIVE_MUTATION"
	CodeAsyncPluginInSyncProcess = "ASYNC_PLUGIN_IN_SYNC_PROCESS"
	CodePluginExecutionFailed    = "PLUGIN_EXECUTION_FAILED"
	CodeProcessCancelled         = "PROCESS_CANCELLED"
	CodeNativePanic              = "NATIVE_PANIC"
)

const nativeErrorPrefix = "postcss-go:native:"

// Error is a structured native-plugin failure. Its Error string is prefixed so
// the Node binding can tell it apart from a CSS syntax error.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Plugin  string `json:"plugin,omitempty"`
	Stage   string `json:"stage,omitempty"`
	Event   string `json:"event,omitempty"`
	Path    string `json:"path,omitempty"`
	cause   error
}

// NewError builds a structured native-plugin error.
func NewError(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

func (e *Error) Error() string {
	if e == nil {
		return nativeErrorPrefix + CodePluginExecutionFailed
	}
	payload, err := json.Marshal(e)
	if err != nil {
		return nativeErrorPrefix + e.Code + ": " + e.Message
	}
	return nativeErrorPrefix + string(payload)
}

// Unwrap returns the underlying cause when one was recorded.
func (e *Error) Unwrap() error { return e.cause }

func (e *Error) withCause(err error) *Error {
	e.cause = err
	return e
}

func invalidOptions(path, message string) *Error {
	return &Error{Code: CodeInvalidPluginOptions, Message: message, Path: path}
}

func asExecutionError(err error) *Error {
	var execution *Error
	if errors.As(err, &execution) {
		return execution
	}
	return nil
}

func pluginFailed(plugin, event string, err error) *Error {
	if existing := asExecutionError(err); existing != nil {
		if existing.Plugin == "" {
			existing.Plugin = plugin
		}
		if existing.Event == "" {
			existing.Event = event
		}
		return existing
	}
	return (&Error{
		Code:    CodePluginExecutionFailed,
		Message: err.Error(),
		Plugin:  plugin,
		Event:   event,
	}).withCause(err)
}

func nativePanic(plugin, event string, recovered any) *Error {
	if existing, ok := recovered.(*Error); ok {
		if existing.Plugin == "" {
			existing.Plugin = plugin
		}
		if existing.Event == "" {
			existing.Event = event
		}
		return existing
	}
	return &Error{
		Code:    CodeNativePanic,
		Message: fmt.Sprint(recovered),
		Plugin:  plugin,
		Event:   event,
	}
}
