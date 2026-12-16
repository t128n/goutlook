package tools

import "goutlook/internal/msoutlook/api"

func ContactTools(ctx ToolContext) []ToolDefinition {
	return []ToolDefinition{
		Tool(
			"search_contacts",
			"Search personal and organizational contacts by name or email.",
			SchemaObject(map[string]any{
				"query": StringProp("contact name or email prefix"),
				"limit": NumberProp("maximum contacts (default 20, max 100)", map[string]any{"default": 20, "minimum": 1, "maximum": 100}),
			}, []string{"query"}),
			func(args map[string]any) ToolResponse {
				query := RequireString(args, "query")
				limit := Integer(args, "limit", 20, 1, 100)
				res := api.SearchContacts(api.SearchContactsOptions{Query: query, Limit: limit})
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(map[string]any{
					"query":    query,
					"count":    len(res.Value),
					"contacts": res.Value,
				})
			},
		),
		Tool(
			"get_contact_details",
			"Get detailed information for a specific contact by ID.",
			SchemaObject(map[string]any{
				"entry_id": StringProp("contact entry ID"),
			}, []string{"entry_id"}),
			func(args map[string]any) ToolResponse {
				entryID := RequireString(args, "entry_id")
				res := api.GetContactDetails(entryID)
				if !res.OK {
					return Fail(string(res.Err.Code), res.Err.Message)
				}
				return OK(res.Value)
			},
		),
	}
}
