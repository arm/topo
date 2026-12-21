package term

type choiceState struct {
	presets         []Preset
	selected        int
	editableText    string
	validate        func(string) error
	validationError error
}

func (s *choiceState) selectPrev() {
	s.selected = max(0, s.selected-1)
}

func (s *choiceState) selectNext() {
	s.selected = min(len(s.presets), s.selected+1)
}

func (s *choiceState) selectEditable() {
	s.selected = len(s.presets)
}

func (s *choiceState) isSelectedEditable() bool {
	return s.selected == len(s.presets)
}

func (s *choiceState) selectedValue() string {
	if s.isSelectedEditable() {
		return s.editableText
	}
	return s.presets[s.selected].Value
}

func (s *choiceState) canSubmit() bool {
	if s.validate == nil {
		return true
	}
	s.validationError = s.validate(s.selectedValue())
	return s.validationError == nil
}

func (s *choiceState) clearValidationError() {
	s.validationError = nil
}
