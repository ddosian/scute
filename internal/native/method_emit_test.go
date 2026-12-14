package native

import (
	"strings"
	"testing"
)

// TestEmitMethodHelpersAreDeterministic checks that every method helper and
// dispatcher is emitted in a fixed order and that the list alias machinery the
// methods rely on is present.
func TestEmitMethodHelpersAreDeterministic(t *testing.T) {
	t.Parallel()
	first, err := emit(minimalProgram())
	if err != nil {
		t.Fatal(err)
	}
	second, err := emit(minimalProgram())
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("emit is not deterministic with method helpers")
	}
	for _, want := range []string{
		"define internal i64 @scute_list_resolve(i64 %value)",
		"store i64 -1, ptr %lenp",
		"define internal i64 @scute_method_append(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_method_pop(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_method_copy(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_m_list_append(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_m_list_extend(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_m_list_insert(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_m_list_sort(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_m_str_split(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_m_str_join(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_m_str_replace(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_m_dict_get(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"define internal i64 @scute_dict_project(i64 %dict, i64 %mode)",
		"define internal i64 @scute_m_set_discard(i64 %recv, i64 %a0, i64 %a1, i64 %argc)",
		"NotImplementedError: case mapping is supported only for ASCII strings",
		"ValueError: empty separator",
		"ValueError: replace() requires a non-empty old string",
		"TypeError: method 'append' is not supported for this type",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("LLVM IR missing %q", want)
		}
	}
}

// TestNativeMethodRecognition pins the recognised method names so a missing
// registration is caught without running a program.
func TestNativeMethodRecognition(t *testing.T) {
	t.Parallel()
	for _, name := range []string{
		"append", "extend", "insert", "pop", "remove", "index", "count",
		"reverse", "sort", "clear", "copy",
		"upper", "lower", "strip", "split", "join", "startswith", "endswith",
		"replace", "find",
		"get", "keys", "values", "items", "update",
		"add", "discard",
	} {
		if !nativeMethod(name) {
			t.Errorf("nativeMethod(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"foo", "setdefault", "popitem"} {
		if nativeMethod(name) {
			t.Errorf("nativeMethod(%q) = true, want false", name)
		}
	}
}
