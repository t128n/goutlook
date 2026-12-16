package config

type GuardrailsStatus struct {
	AllowSendDirect bool   `json:"allow_send_direct"`
	Policy          string `json:"policy"`
}

type SendCheck struct {
	OK      bool
	Code    string
	Message string
}

// Guardrails reads config.json at check time so edits take effect without restart.
type Guardrails struct {
	provider func() (Config, error)
}

func NewGuardrails(cfg Config) *Guardrails {
	return &Guardrails{provider: func() (Config, error) { return cfg, nil }}
}

func GuardrailsFromPaths(paths AppPaths) *Guardrails {
	return &Guardrails{provider: func() (Config, error) { return LoadConfig(paths) }}
}

func (g *Guardrails) config() (Config, error) {
	return g.provider()
}

func (g *Guardrails) Status() (GuardrailsStatus, error) {
	cfg, err := g.config()
	if err != nil {
		return GuardrailsStatus{}, err
	}
	return GuardrailsStatus{
		AllowSendDirect: cfg.AllowSend,
		Policy:          "create_draft never sends. Sending requires allow_send=true in config.json and confirm=true.",
	}, nil
}

func (g *Guardrails) CanSend() (SendCheck, error) {
	cfg, err := g.config()
	if err != nil {
		return SendCheck{}, err
	}
	if cfg.AllowSend {
		return SendCheck{OK: true}, nil
	}
	return SendCheck{
		OK:   false,
		Code: "ALLOW_SEND_DISABLED",
		Message: "Sending is disabled. The draft is still saved; review it in Outlook and click Send, " +
			"or enable sending by setting allow_send: true in config.json.",
	}, nil
}
