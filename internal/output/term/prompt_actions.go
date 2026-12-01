package term

// PromptAction binds a shortcut that can replace the editable value without submitting it.
type PromptAction struct {
	key   rune
	value string
}

// ValuePromptAction replaces the input.
func ValuePromptAction(key rune, value string) PromptAction {
	return PromptAction{key: key, value: value}
}
