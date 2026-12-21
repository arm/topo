package term

type choiceState struct {
	presets      []Preset
	selected     int
	editableText string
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
