package term

type choiceState struct {
	choices         []Choice
	selected        int
	editableText    string
	validate        func(string) error
	validationError error
}

func (s *choiceState) selectPrev() {
	s.selected = max(0, s.selected-1)
}

func (s *choiceState) selectNext() {
	s.selected = min(len(s.choices), s.selected+1)
}

func (s *choiceState) selectEditable() {
	s.selected = len(s.choices)
}

func (s *choiceState) isSelectedEditable() bool {
	return s.selected == len(s.choices)
}

func (s *choiceState) selectedValue() string {
	if s.isSelectedEditable() {
		return s.editableText
	}
	return s.choices[s.selected].value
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
