package reward

type SelectionController struct {
	options []string
	sel     int
	done    bool
}

func NewSelection(options []string) *SelectionController {
	return &SelectionController{options: options, sel: -1}
}

func (s *SelectionController) Select(i int) bool {
	if i < 0 || i >= len(s.options) {
		return false
	}
	s.sel = i
	return true
}

func (s *SelectionController) Selected() (string, bool) {
	if s.sel < 0 || s.sel >= len(s.options) {
		return "", false
	}
	return s.options[s.sel], true
}

func (s *SelectionController) Confirm() (string, bool) {
	v, ok := s.Selected()
	if !ok {
		return "", false
	}
	s.done = true
	return v, true
}

func (s *SelectionController) Done() bool { return s.done }

func (s *SelectionController) Reset(options []string) {
	s.options = options
	s.sel = -1
	s.done = false
}
