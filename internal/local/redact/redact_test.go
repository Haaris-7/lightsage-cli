package redact

import (
	"reflect"
	"testing"
)

func TestString(t *testing.T) {
	got := String("key sk_test_12345 and abc", []string{"sk_test_12345", "abc", ""})
	if got != "key *** and abc" {
		t.Fatalf("got %q", got)
	}
}

func TestValueLongestFirst(t *testing.T) {
	value := map[string]any{"a": []any{"token-abcdefgh-long"}, "b": map[string]any{"c": "token-abcdefgh"}, "n": 3.0}
	got := Value(value, []string{"token-abcdefgh", "token-abcdefgh-long"})
	want := map[string]any{"a": []any{"***"}, "b": map[string]any{"c": "***"}, "n": 3.0}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
}

func TestStruct(t *testing.T) {
	type inner struct {
		Text string   `json:"text"`
		List []string `json:"list"`
	}
	got := Struct(inner{Text: "a sk_live_abcdefgh", List: []string{"sk_live_abcdefgh"}}, []string{"sk_live_abcdefgh"})
	if got.Text != "a ***" || got.List[0] != "***" {
		t.Fatalf("got %#v", got)
	}
}

func TestJSONSecrets(t *testing.T) {
	got := JSONSecrets(`{"type":"oauth","access":"a-very-long-access-token-value"}`)
	if !reflect.DeepEqual(got, []string{"a-very-long-access-token-value"}) {
		t.Fatalf("got %v", got)
	}
	if len(JSONSecrets("not json")) != 0 {
		t.Fatal("expected none")
	}
}
