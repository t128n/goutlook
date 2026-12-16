package mockmcp

import (
	"fmt"
	"runtime"
	"strings"
	"time"
)

func handleOutlookLogin(s *Server, args map[string]any) any {
	force := booleanArg(args, "force", false)
	if force {
		return map[string]any{
			"status":  "SUCCESS",
			"message": "Outlook login completed and session saved.",
		}
	}
	return map[string]any{
		"status":  "ALREADY_AUTHENTICATED",
		"message": "Existing session refreshed successfully.",
	}
}

func handleOutlookStatus(s *Server, args map[string]any) any {
	expiry := formatTime(s.currentTime().Add(time.Hour))
	return map[string]any{
		"has_session":     true,
		"outlook_token":   true,
		"outlook_expiry":  expiry,
		"graph_token":     true,
		"graph_expiry":    expiry,
		"substrate_token": false,
		"status":          "AUTHENTICATED",
	}
}

func handleHealthCheck(s *Server, args map[string]any) any {
	expiry := formatTime(s.currentTime().Add(time.Hour))
	return map[string]any{
		"version":         mockVersion,
		"platform":        runtime.GOOS + " " + runtime.GOARCH,
		"session_present": true,
		"token_valid":     true,
		"token_expiry":    expiry,
		"guardrails": map[string]any{
			"allow_send_direct": s.allowSend,
			"policy":            guardrailPolicy,
		},
		"status": "OK",
	}
}

func handleGuardrailsStatus(s *Server, args map[string]any) any {
	return map[string]any{
		"allow_send_direct": s.allowSend,
		"policy":            guardrailPolicy,
	}
}

func handleWhoAmI(s *Server, args map[string]any) any {
	total, unread := s.folderCountsLocked(folderInboxID)
	return map[string]any{
		"display_name": userDisplayName,
		"email":        userEmail,
		"inbox_unread": unread,
		"inbox_total":  total,
	}
}

func predicateArg(args map[string]any, key string) map[string]any {
	value, exists := args[key]
	if !exists || value == nil {
		return map[string]any{}
	}
	if m, ok := value.(map[string]any); ok {
		if m == nil {
			return map[string]any{}
		}
		return m
	}
	truthy := true
	switch x := value.(type) {
	case bool:
		truthy = x
	case string:
		truthy = x != ""
	case float64:
		truthy = x != 0
	case int:
		truthy = x != 0
	case int64:
		truthy = x != 0
	}
	if !truthy {
		return map[string]any{}
	}
	panic(errInvalid(fmt.Sprintf("%s must be an object", key)))
}

func handleListRules(s *Server, args map[string]any) any {
	out := make([]map[string]any, 0, len(s.rules))
	for _, r := range s.rules {
		out = append(out, s.ruleMap(r))
	}
	return out
}

func handleCreateRule(s *Server, args map[string]any) any {
	name := requireString(args, "name")
	sequence := integerArg(args, "sequence", 1, 1, 100)
	conditions := predicateArg(args, "conditions")
	actions := predicateArg(args, "actions")
	confirmed := confirmArg(args)
	if !confirmed {
		panic(errConfirmRequired("create_rule"))
	}
	id := s.newRuleIDLocked()
	s.rules = append(s.rules, &rule{
		ID:          id,
		DisplayName: name,
		Sequence:    sequence,
		IsEnabled:   true,
		Conditions:  conditions,
		Actions:     actions,
	})
	return map[string]any{"ok": true, "id": id}
}

func (s *Server) findRuleIndexLocked(ruleID string) int {
	for i, r := range s.rules {
		if r.ID == ruleID {
			return i
		}
	}
	return -1
}

func handleToggleRule(s *Server, args map[string]any) any {
	ruleID := requireString(args, "rule_id")
	enabled := booleanArg(args, "enabled", true)
	confirmed := confirmArg(args)
	if !confirmed {
		panic(errConfirmRequired("toggle_rule"))
	}
	idx := s.findRuleIndexLocked(ruleID)
	if idx < 0 {
		panic(errNotFound(fmt.Sprintf("Rule not found: %s", ruleID)))
	}
	s.rules[idx].IsEnabled = enabled
	return map[string]any{"ok": true, "rule_id": ruleID, "enabled": enabled}
}

func handleDeleteRule(s *Server, args map[string]any) any {
	ruleID := requireString(args, "rule_id")
	confirmed := confirmArg(args)
	if !confirmed {
		panic(errConfirmRequired("delete_rule"))
	}
	idx := s.findRuleIndexLocked(ruleID)
	if idx < 0 {
		panic(errNotFound(fmt.Sprintf("Rule not found: %s", ruleID)))
	}
	s.rules = append(s.rules[:idx], s.rules[idx+1:]...)
	return map[string]any{"ok": true, "rule_id": ruleID, "deleted": true}
}

func handleSearchContacts(s *Server, args map[string]any) any {
	query := requireString(args, "query")
	limit := integerArg(args, "limit", 20, 1, 100)
	lowerQuery := strings.ToLower(query)
	contacts := make([]map[string]any, 0)
	for _, c := range s.contacts {
		if len(contacts) >= limit {
			break
		}
		if strings.Contains(strings.ToLower(c.Name), lowerQuery) || strings.Contains(strings.ToLower(c.Email), lowerQuery) {
			contacts = append(contacts, s.contactMap(c))
		}
	}
	return map[string]any{
		"query":    query,
		"count":    len(contacts),
		"contacts": contacts,
	}
}

func handleGetContactDetails(s *Server, args map[string]any) any {
	entryID := requireString(args, "entry_id")
	for _, c := range s.contacts {
		if c.ID == entryID {
			return s.contactMap(c)
		}
	}
	panic(errNotFound(fmt.Sprintf("Contact not found: %s", entryID)))
}
