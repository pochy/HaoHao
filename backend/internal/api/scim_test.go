package api

import (
	"encoding/json"
	"testing"
)

func TestApplySCIMGroupPatchReplaceMembers(t *testing.T) {
	body := SCIMGroupBody{ExternalID: "group-1", DisplayName: "Group 1"}
	value := json.RawMessage(`[{"value":"user-1","display":"User 1"},{"value":"user-2"}]`)
	if err := applySCIMGroupPatch(&body, SCIMPatchOperation{Op: "replace", Path: "members", Value: value}); err != nil {
		t.Fatalf("applySCIMGroupPatch() error = %v", err)
	}
	if len(body.Members) != 2 || body.Members[0].Value != "user-1" || body.Members[1].Value != "user-2" {
		t.Fatalf("members = %#v", body.Members)
	}
}

func TestProvisionedGroupInputFromSCIM(t *testing.T) {
	got := provisionedGroupInputFromSCIM(SCIMGroupBody{
		ExternalID:  "external-group",
		DisplayName: "External Group",
		Members: []SCIMGroupMemberBody{
			{Value: " user-1 "},
			{Value: ""},
			{Value: "user-2"},
		},
	})
	if got.ExternalID != "external-group" || got.DisplayName != "External Group" {
		t.Fatalf("group input = %#v", got)
	}
	if len(got.Members) != 2 || got.Members[0] != "user-1" || got.Members[1] != "user-2" {
		t.Fatalf("members = %#v", got.Members)
	}
}
