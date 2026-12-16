package api

import (
	"reflect"
	"testing"
)

func TestIsExchangeRestBaseURL(t *testing.T) {
	if !IsExchangeRestBaseURL("https://outlook.office.com/api/v2.0") {
		t.Fatal("expected Exchange REST detection")
	}
	if IsExchangeRestBaseURL("https://graph.microsoft.com/v1.0") {
		t.Fatal("graph should not be Exchange REST")
	}
}

func TestToExchangeRestPayloadDraftAndReply(t *testing.T) {
	payload := map[string]any{
		"subject": "Test",
		"body": map[string]any{
			"contentType": "text",
			"content":     "Hello",
		},
		"toRecipients": []any{
			map[string]any{"emailAddress": map[string]any{"address": "a@example.com"}},
		},
		"ccRecipients": []any{},
	}
	got := ToExchangeRestPayload(payload)
	expected := map[string]any{
		"Subject": "Test",
		"Body": map[string]any{
			"ContentType": "Text",
			"Content":     "Hello",
		},
		"ToRecipients": []any{
			map[string]any{"EmailAddress": map[string]any{"Address": "a@example.com"}},
		},
		"CcRecipients": []any{},
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("got=%#v expected=%#v", got, expected)
	}
}

func TestToExchangeRestPayloadMappings(t *testing.T) {
	comment := ToExchangeRestPayload(map[string]any{"comment": "Reply text"})
	if !reflect.DeepEqual(comment, map[string]any{"Comment": "Reply text"}) {
		t.Fatalf("comment=%#v", comment)
	}
	htmlFlag := ToExchangeRestPayload(map[string]any{
		"body": map[string]any{"contentType": "html", "content": "<p>Hi</p>"},
		"flag": map[string]any{"flagStatus": "flagged"},
	})
	expected := map[string]any{
		"Body": map[string]any{"ContentType": "HTML", "Content": "<p>Hi</p>"},
		"Flag": map[string]any{"FlagStatus": "Flagged"},
	}
	if !reflect.DeepEqual(htmlFlag, expected) {
		t.Fatalf("htmlFlag=%#v", htmlFlag)
	}
	attachment := ToExchangeRestPayload(map[string]any{
		"@odata.type":  "#microsoft.graph.fileAttachment",
		"name":         "a.txt",
		"contentBytes": "abc",
	})
	expectedAtt := map[string]any{
		"@odata.type":  "#Microsoft.OutlookServices.FileAttachment",
		"Name":         "a.txt",
		"ContentBytes": "abc",
	}
	if !reflect.DeepEqual(attachment, expectedAtt) {
		t.Fatalf("attachment=%#v", attachment)
	}
	attendeeType := ToExchangeRestPayload(map[string]any{
		"attendees": []any{
			map[string]any{"type": "required", "emailAddress": map[string]any{"address": "x@y.com"}},
		},
	})
	expectedAttendee := map[string]any{
		"Attendees": []any{
			map[string]any{"Type": "Required", "EmailAddress": map[string]any{"Address": "x@y.com"}},
		},
	}
	if !reflect.DeepEqual(attendeeType, expectedAttendee) {
		t.Fatalf("attendeeType=%#v", attendeeType)
	}
}
