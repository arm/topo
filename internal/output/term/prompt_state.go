package term

import "context"

type choiceState struct {
	choices         []Choice
	selected        int
	editableText    string
	validate        func(string) error
	validationError error
	pickerRequested bool
}

func (s *choiceState) selectPrev() {
	s.selected = max(0, s.selected-1)
}

func (s *choiceState) selectNext() {
	s.selected = min(len(s.choices), s.selected+1)
}

func (s *choiceState) selectEditable() {
	s.selected = len(s.choices)
	s.pickerRequested = false
}

func (s *choiceState) isEditing() bool {
	return s.selected == len(s.choices)
}

func (s *choiceState) clearValidationError() {
	s.validationError = nil
}

func (s *choiceState) confirm() bool {
	if s.isPickerSelected() != nil {
		s.pickerRequested = true
		return true
	}
	if s.validate != nil {
		s.validationError = s.validate(s.selectedValue())
	}
	return s.validationError == nil
}

func (s *choiceState) isPickerSelected() func(context.Context) (string, error) {
	if s.isEditing() {
		return nil
	}
	return s.choices[s.selected].pick
}

func (s *choiceState) selectedValue() string {
	if s.isEditing() {
		return s.editableText
	}
	return s.choices[s.selected].value
}
