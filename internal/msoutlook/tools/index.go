package tools

type CreateToolsOptions struct {
	Version string
}

func CreateTools(ctx ToolContext) *ToolRegistry {
	definitions := make([]ToolDefinition, 0, 29)
	definitions = append(definitions, AuthTools(ctx)...)
	definitions = append(definitions, MailReadTools(ctx)...)
	definitions = append(definitions, MailWriteTools(ctx)...)
	definitions = append(definitions, HealthTools(ctx)...)
	definitions = append(definitions, CalendarReadTools(ctx)...)
	definitions = append(definitions, CalendarWriteTools(ctx)...)
	definitions = append(definitions, RuleTools(ctx)...)
	definitions = append(definitions, ContactTools(ctx)...)
	return NewToolRegistry(definitions, struct{ Version string }{Version: ctx.Version})
}
