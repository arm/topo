package term

import "context"

type promptActionKind uint8

const (
	// Foreground actions replace the input before the prompt handles another key.
	foregroundAction promptActionKind = iota
	// Background actions resolve a value while the prompt remains editable.
	backgroundAction
)

// PromptAction binds a shortcut that can replace the editable value without submitting it.
type PromptAction struct {
	kind    promptActionKind
	key     rune
	value   string
	valueFn func(context.Context) (string, error)
}

// NewForegroundAction replaces the input immediately when the shortcut is pressed.
func NewForegroundAction(key rune, value string) PromptAction {
	return PromptAction{kind: foregroundAction, key: key, value: value}
}

// NewBackgroundAction replaces the current input when valueFn succeeds while the prompt is open.
// valueFn must return when its context is canceled.
func NewBackgroundAction(key rune, valueFn func(context.Context) (string, error)) PromptAction {
	if valueFn == nil {
		panic("internal error: background prompt action requires a callback")
	}
	return PromptAction{kind: backgroundAction, key: key, valueFn: valueFn}
}
