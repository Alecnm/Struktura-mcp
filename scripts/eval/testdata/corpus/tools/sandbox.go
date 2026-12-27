package tools

// SandboxManager creates and resets disposable test sandboxes.
type SandboxManager struct {
	registry *Registry
}

func NewSandboxManager(registry *Registry) *SandboxManager {
	return &SandboxManager{registry: registry}
}

// CreateSandbox creates a new disposable sandbox environment.
func (m *SandboxManager) CreateSandbox(name, image string) string {
	m.registry.Register(name, image)
	return "sandbox-" + name
}
