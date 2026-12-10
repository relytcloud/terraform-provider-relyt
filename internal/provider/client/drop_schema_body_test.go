package client

import (
	"encoding/json"
	"testing"
)

func TestDropSchemaBody(t *testing.T) {
	db, cat, name := "db", "cat", "s"
	yes, no := true, false
	cases := []struct {
		name    string
		cascade *bool
		want    string
	}{
		{"unset", nil, `{"database":"db","catalog":"cat","name":"s"}`},
		{"false", &no, `{"database":"db","catalog":"cat","name":"s"}`},
		{"true", &yes, `{"database":"db","catalog":"cat","name":"s","cascade":true}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			props := map[string]*string{"k": &name}
			got, err := json.Marshal(DropSchemaBody(Schema{Database: &db, Catalog: &cat, Name: &name, Properties: props, TableFormat: &name, Cascade: c.cascade}))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Fatalf("body = %s, want %s", got, c.want)
			}
		})
	}
}
