package term

import "context"

type promptState struct {
	choices         []Choice
	selected        int
	editableText    string
	validate        func(string) error
	validationError error
	pickerRequested bool
}

func (s *promptState) selectPrev() {
	s.selected = max(0, s.selected-1)
}

func (s *promptState) selectNext() {
	s.selected = min(len(s.choices), s.selected+1)
}

func (s *promptState) selectEditable() {
	s.selected = len(s.choices)
	s.pickerRequested = false
}

func (s promptState) afterPicker(result pickerResult) promptState {
	s.editableText, s.validationError = resolvePickerResult(s.editableText, result)
	s.selectEditable()
	return s
}

func (s *promptState) isEditing() bool {
	return s.selected == len(s.choices)
}

func (s *promptState) clearValidationError() {
	s.validationError = nil
}

func (s *promptState) confirm() bool {
	if s.selectedPicker() != nil {
		s.pickerRequested = true
		return true
	}
	if s.validate != nil {
		s.validationError = s.validate(s.selectedValue())
	}
	return s.validationError == nil
}

func (s *promptState) selectedPicker() func(context.Context) (string, error) {
	if s.isEditing() {
		return nil
	}
	return s.choices[s.selected].pick
}

func (s *promptState) selectedValue() string {
	if s.isEditing() {
		return s.editableText
	}
	return s.choices[s.selected].value
}
