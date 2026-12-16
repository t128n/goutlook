package api

import (
	"fmt"

	"goutlook/internal/msoutlook/types"
)

type ContactSummary struct {
	EntryID     string `json:"entry_id"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	JobTitle    string `json:"job_title,omitempty"`
	Department  string `json:"department,omitempty"`
	CompanyName string `json:"company_name,omitempty"`
	MobilePhone string `json:"mobile_phone,omitempty"`
}

func firstArrayEmail(v any, field string) string {
	arr := asArray(v)
	if len(arr) == 0 {
		return ""
	}
	first, _ := arr[0].(map[string]any)
	return getString(first, field)
}

func mapPerson(p map[string]any) map[string]any {
	return map[string]any{
		"entry_id":     getString(p, "id"),
		"name":         getString(p, "displayName"),
		"email":        firstArrayEmail(p["scoredEmailAddresses"], "address"),
		"job_title":    getString(p, "jobTitle"),
		"department":   getString(p, "department"),
		"company_name": getString(p, "companyName"),
	}
}

func mapContact(c map[string]any) map[string]any {
	return map[string]any{
		"entry_id":     getString(c, "id"),
		"name":         getString(c, "displayName"),
		"email":        firstArrayEmail(c["emailAddresses"], "address"),
		"job_title":    getString(c, "jobTitle"),
		"department":   getString(c, "department"),
		"company_name": getString(c, "companyName"),
		"mobile_phone": getString(c, "mobilePhone"),
	}
}

type SearchContactsOptions struct {
	Query string
	Limit int
}

func SearchContacts(options SearchContactsOptions) types.Result[[]any] {
	limit := options.Limit
	if limit == 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	query := buildQuery(
		queryPair{"$top", fmt.Sprintf("%d", limit)},
		queryPair{"$search", `"` + options.Query + `"`},
		queryPair{"$select", "id,displayName,emailAddresses,jobTitle,department,companyName,mobilePhone"},
	)
	res := GraphRequest("/me/contacts?" + query)
	if !res.OK {
		peopleRes := GraphRequest("/me/people?$search=\"" + encodeURIComponent(options.Query) + "\"&$top=" + fmt.Sprintf("%d", limit))
		if peopleRes.OK {
			peopleMap, _ := peopleRes.Value.(map[string]any)
			people := make([]any, 0)
			for _, raw := range asArray(peopleMap["value"]) {
				p, _ := raw.(map[string]any)
				people = append(people, mapPerson(p))
			}
			return types.Ok(people)
		}
		return types.Err[[]any](res.Err)
	}
	resMap, _ := res.Value.(map[string]any)
	contacts := make([]any, 0)
	for _, raw := range asArray(resMap["value"]) {
		c, _ := raw.(map[string]any)
		contacts = append(contacts, mapContact(c))
	}
	return types.Ok(contacts)
}

func GetContactDetails(entryID string) types.Result[map[string]any] {
	res := GraphRequest("/me/contacts/" + encodeURIComponent(entryID))
	if !res.OK {
		peopleRes := GraphRequest("/me/people/" + encodeURIComponent(entryID))
		if peopleRes.OK {
			p, _ := peopleRes.Value.(map[string]any)
			return types.Ok(mapPerson(p))
		}
		return types.Err[map[string]any](res.Err)
	}
	c, _ := res.Value.(map[string]any)
	return types.Ok(mapContact(c))
}
