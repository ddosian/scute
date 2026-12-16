package native

import "fmt"

// Truthiness and printing for containers. Both are thin wrappers over the
// representation writer and the assembly runtime's scalar formatter, so the
// only container-specific rule is that emptiness decides truth.

func (e *emitter) emitContainerTruth() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_truth_value(i64 %%value) {
entry:
  %%tag = and i64 %%value, 7
  %%is_list = icmp eq i64 %%tag, 6
  %%is_tuple = icmp eq i64 %%tag, 7
  %%is_seq = or i1 %%is_list, %%is_tuple
  br i1 %%is_seq, label %%sequence, label %%check_obj
check_obj:
  %%is_obj = icmp eq i64 %%tag, 0
  br i1 %%is_obj, label %%object, label %%delegate
sequence:
  %%live = call i64 @scute_list_resolve(i64 %%value)
  %%ptraddr = and i64 %%live, -8
  %%ptr = inttoptr i64 %%ptraddr to ptr
  %%len = load i64, ptr %%ptr
  %%truth = icmp ne i64 %%len, 0
  %%raw = zext i1 %%truth to i64
  ret i64 %%raw
object:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%value)
  %%optraddr = and i64 %%resolved, -8
  %%optr = inttoptr i64 %%optraddr to ptr
  %%kind = load i64, ptr %%optr
  %%is_range = icmp eq i64 %%kind, 9
  %%is_dict = icmp eq i64 %%kind, %d
  %%is_set = icmp eq i64 %%kind, %d
  %%is_mapping = or i1 %%is_dict, %%is_set
  br i1 %%is_range, label %%range, label %%check_mapping
check_mapping:
  br i1 %%is_mapping, label %%mapping, label %%check_bigint
check_bigint:
  %%is_bigint = icmp eq i64 %%kind, %d
  br i1 %%is_bigint, label %%bigint, label %%check_buffer
check_buffer:
  %%is_bytes = icmp eq i64 %%kind, %d
  %%is_bytearray = icmp eq i64 %%kind, %d
  %%is_buffer = or i1 %%is_bytes, %%is_bytearray
  br i1 %%is_buffer, label %%buffer, label %%check_instance
check_instance:
  %%is_instance = icmp eq i64 %%kind, %d
  br i1 %%is_instance, label %%instance, label %%iterator
instance:
  %%itraw = call i64 @scute_instance_truth(i64 %%resolved)
  ret i64 %%itraw
buffer:
  %%buflenp = getelementptr i64, ptr %%optr, i64 1
  %%buflen = load i64, ptr %%buflenp
  %%buftruth = icmp ne i64 %%buflen, 0
  %%bufraw = zext i1 %%buftruth to i64
  ret i64 %%bufraw
mapping:
  %%mlenp = getelementptr i64, ptr %%optr, i64 1
  %%mlen = load i64, ptr %%mlenp
  %%mtruth = icmp ne i64 %%mlen, 0
  %%mraw = zext i1 %%mtruth to i64
  ret i64 %%mraw
range:
  %%rlen = call i64 @scute_range_length(i64 %%resolved)
  %%rtruth = icmp ne i64 %%rlen, 0
  %%rraw = zext i1 %%rtruth to i64
  ret i64 %%rraw
bigint:
  %%blenp = getelementptr i64, ptr %%optr, i64 2
  %%blen = load i64, ptr %%blenp
  %%btruth = icmp ne i64 %%blen, 0
  %%braw = zext i1 %%btruth to i64
  ret i64 %%braw
iterator:
  ret i64 1
delegate:
  %%result = call i64 @scute_rt_truth(i64 %%value)
  ret i64 %%result
}

define internal i64 @scute_truth_tagged(i64 %%value) {
entry:
  %%raw = call i64 @scute_truth_value(i64 %%value)
  %%shifted = shl i64 %%raw, 3
  %%tagged = or i64 %%shifted, 2
  ret i64 %%tagged
}

`, containerKindDict, containerKindSet, containerKindBigInt,
		containerKindBytes, containerKindByteArray, containerKindInstance)
}

func (e *emitter) emitPrintSupport() {
	fmt.Fprintf(&e.out, `define internal void @scute_print_value(i64 %%value) {
entry:
  %%pos = call i64 @scute_repr_into(i64 %%value, i64 0, ptr @.scute_repr_buf, i64 0, i64 0)
  %%np = getelementptr [%d x i8], ptr @.scute_repr_buf, i64 0, i64 %%pos
  store i8 0, ptr %%np
  %%base = getelementptr [%d x i8], ptr @.scute_repr_buf, i64 0, i64 0
  call void @scute_rt_write_raw(ptr %%base)
  ret void
}

`, containerReprBytes, containerReprBytes)
}
