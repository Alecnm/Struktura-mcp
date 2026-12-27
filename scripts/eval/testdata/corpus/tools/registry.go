package tools

// Registry stores disposable test sandbox definitions.
type Registry struct {
	defs map[string]string
}

func (r *Registry) Register(name, image string) {
	if r.defs == nil {
		r.defs = map[string]string{}
	}
	r.defs[name] = image
}
