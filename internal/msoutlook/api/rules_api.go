package api

import (
	"goutlook/internal/msoutlook/types"
)

func ListRules() types.Result[[]any] {
	res := GraphRequest("/me/mailFolders/inbox/messageRules")
	if !res.OK {
		return types.Err[[]any](res.Err)
	}
	listRes := expectGraphList(res.Value, "GET /me/mailFolders/inbox/messageRules")
	if !listRes.OK {
		return types.Err[[]any](listRes.Err)
	}
	rules := make([]any, 0, len(listRes.Value))
	for _, raw := range listRes.Value {
		r, _ := raw.(map[string]any)
		sequence := getAny(r, "sequence")
		if sequence == nil || !truthy(sequence) {
			sequence = 1
		}
		item := map[string]any{
			"id":           getString(r, "id"),
			"display_name": getString(r, "displayName"),
			"sequence":     sequence,
			"is_enabled":   coalesceBool(r, "isEnabled"),
		}
		if v, ok := r["conditions"]; ok {
			item["conditions"] = v
		}
		if v, ok := r["actions"]; ok {
			item["actions"] = v
		}
		rules = append(rules, item)
	}
	return types.Ok(rules)
}

type CreateRuleOptions struct {
	DisplayName string
	Sequence    int
	Conditions  any
	Actions     any
}

func CreateRule(options CreateRuleOptions) types.Result[map[string]any] {
	sequence := options.Sequence
	if sequence == 0 {
		sequence = 1
	}
	payload := map[string]any{
		"displayName": options.DisplayName,
		"sequence":    sequence,
		"isEnabled":   true,
		"conditions":  options.Conditions,
		"actions":     options.Actions,
	}
	res := GraphRequest("/me/mailFolders/inbox/messageRules", GraphRequestOptions{Method: "POST", Body: payload, HasBody: true})
	if !res.OK {
		return types.Err[map[string]any](res.Err)
	}
	resMap, _ := res.Value.(map[string]any)
	return types.Ok(map[string]any{"id": getString(resMap, "id")})
}

func ToggleRule(ruleID string, enabled bool) types.Result[struct{}] {
	res := GraphRequest("/me/mailFolders/inbox/messageRules/"+encodeURIComponent(ruleID), GraphRequestOptions{
		Method:  "PATCH",
		Body:    map[string]any{"isEnabled": enabled},
		HasBody: true,
	})
	if !res.OK {
		return types.Err[struct{}](res.Err)
	}
	return types.Ok(struct{}{})
}

func DeleteRule(ruleID string) types.Result[struct{}] {
	res := GraphRequest("/me/mailFolders/inbox/messageRules/"+encodeURIComponent(ruleID), GraphRequestOptions{
		Method: "DELETE",
	})
	if !res.OK {
		return types.Err[struct{}](res.Err)
	}
	return types.Ok(struct{}{})
}
