package service

import "testing"

func TestDataScopeManagerTuplesIncludesScopeAndMemberTuples(t *testing.T) {
	tuples := dataScopeManagerTuples("scope-public-id", []DatasetScopeManager{
		{PublicID: "user-public-id"},
		{PublicID: "   "},
	})

	want := []OpenFGATuple{
		{User: "user:user-public-id", Relation: "owner", Object: "data_scope:scope-public-id"},
		{User: "user:user-public-id", Relation: "dataset_creator", Object: "data_scope:scope-public-id"},
		{User: "user:user-public-id", Relation: "work_table_creator", Object: "data_scope:scope-public-id"},
		{User: "user:user-public-id", Relation: "pipeline_creator", Object: "data_scope:scope-public-id"},
	}
	if len(tuples) != len(want) {
		t.Fatalf("tuple count = %d, want %d: %#v", len(tuples), len(want), tuples)
	}
	for i := range want {
		if tuples[i] != want[i] {
			t.Fatalf("tuple[%d] = %#v, want %#v", i, tuples[i], want[i])
		}
	}
}
