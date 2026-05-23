package service

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeProvisionedGroup(t *testing.T) {
	got, err := normalizeProvisionedGroup(ProvisionedGroupInput{
		ExternalID:  " ext-group-1 ",
		DisplayName: " Engineering ",
		Members:     []string{" user-1 ", "user-1", "", "user-2"},
	})
	if err != nil {
		t.Fatalf("normalizeProvisionedGroup() error = %v", err)
	}
	if got.ExternalID != "ext-group-1" || got.DisplayName != "Engineering" {
		t.Fatalf("normalized group = %#v", got)
	}
	if len(got.Members) != 2 || got.Members[0] != "user-1" || got.Members[1] != "user-2" {
		t.Fatalf("normalized members = %#v", got.Members)
	}
}

func TestNormalizeProvisionedGroupRequiresExternalIDAndDisplayName(t *testing.T) {
	if _, err := normalizeProvisionedGroup(ProvisionedGroupInput{DisplayName: "Engineering"}); !errors.Is(err, ErrInvalidSCIMUser) {
		t.Fatalf("missing external id error = %v, want %v", err, ErrInvalidSCIMUser)
	}
	if _, err := normalizeProvisionedGroup(ProvisionedGroupInput{ExternalID: "engineering"}); !errors.Is(err, ErrInvalidSCIMUser) {
		t.Fatalf("missing display name error = %v, want %v", err, ErrInvalidSCIMUser)
	}
}

func TestSCIMGroupNameIsStableAndBounded(t *testing.T) {
	got := scimGroupName("Engineering Team/東京")
	if got != "scim-engineering-team-6296dc22" {
		t.Fatalf("scimGroupName() = %q", got)
	}
	if scimGroupName("A/B") == scimGroupName("A B") {
		t.Fatal("scimGroupName() should include external id entropy")
	}
	long := scimGroupName("prefix-" + strings.Repeat("a", maxIAMGroupNameLength*2))
	if len(long) > maxIAMGroupNameLength {
		t.Fatalf("scimGroupName() length = %d, want <= %d", len(long), maxIAMGroupNameLength)
	}
}
