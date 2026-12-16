package tools

import "goutlook/internal/msoutlook/api"

func RuleTools(ctx ToolContext) []ToolDefinition {
	return []ToolDefinition{
		Tool(
			"list_rules",
			"List inbox rules and their status. Read-only.",
			SchemaObject(map[string]any{}, nil),
			func(args map[string]any) ToolResponse {
				res := api.ListRules()
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(res.Value)
			},
		),
		Tool(
			"create_rule",
			"Create an inbox rule. Requires confirm=true.",
			SchemaObject(map[string]any{
				"name":       StringProp("rule display name"),
				"sequence":   NumberProp("execution order sequence number (default 1)", map[string]any{"default": 1}),
				"conditions": map[string]any{"type": "object", "description": "JSON conditions matching Graph RulePredicates"},
				"actions":    map[string]any{"type": "object", "description": "JSON actions matching Graph RuleActions"},
				"confirm":    BooleanProp("must be true to create rule", map[string]any{"default": false}),
			}, []string{"name", "conditions", "actions"}),
			func(args map[string]any) ToolResponse {
				name := RequireString(args, "name")
				sequence := Integer(args, "sequence", 1, 1, 100)
				conditions := valueOrEmptyObject(args["conditions"])
				actions := valueOrEmptyObject(args["actions"])
				confirmed := Boolean(args, "confirm", false)
				if !confirmed {
					return confirmRequired("create_rule")
				}
				res := api.CreateRule(api.CreateRuleOptions{
					DisplayName: name,
					Sequence:    sequence,
					Conditions:  conditions,
					Actions:     actions,
				})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "id": res.Value["id"]})
			},
		),
		Tool(
			"toggle_rule",
			"Enable or disable an inbox rule. Requires confirm=true.",
			SchemaObject(map[string]any{
				"rule_id": StringProp("rule ID"),
				"enabled": BooleanProp("true to enable, false to disable"),
				"confirm": BooleanProp("must be true to update rule", map[string]any{"default": false}),
			}, []string{"rule_id", "enabled"}),
			func(args map[string]any) ToolResponse {
				ruleID := RequireString(args, "rule_id")
				enabled := Boolean(args, "enabled", true)
				confirmed := Boolean(args, "confirm", false)
				if !confirmed {
					return confirmRequired("toggle_rule")
				}
				res := api.ToggleRule(ruleID, enabled)
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "rule_id": ruleID, "enabled": enabled})
			},
		),
		Tool(
			"delete_rule",
			"Delete an inbox rule. Requires confirm=true.",
			SchemaObject(map[string]any{
				"rule_id": StringProp("rule ID to delete"),
				"confirm": BooleanProp("must be true to delete", map[string]any{"default": false}),
			}, []string{"rule_id"}),
			func(args map[string]any) ToolResponse {
				ruleID := RequireString(args, "rule_id")
				confirmed := Boolean(args, "confirm", false)
				if !confirmed {
					return confirmRequired("delete_rule")
				}
				res := api.DeleteRule(ruleID)
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{"ok": true, "rule_id": ruleID, "deleted": true})
			},
		),
	}
}

func valueOrEmptyObject(value any) any {
	if !valueTruthy(value) {
		return map[string]any{}
	}
	return value
}

func valueTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0
	case int:
		return x != 0
	case int64:
		return x != 0
	default:
		return true
	}
}
