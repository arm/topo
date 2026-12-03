package parameter

type Source interface {
	parameterSource()
}

// FactSource is the dotted path to a target fact.
type FactSource string

func (FactSource) parameterSource() {}

// URLSource is the address of a browser picker.
type URLSource string

func (URLSource) parameterSource() {}
