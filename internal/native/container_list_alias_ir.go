package native

import "fmt"

// List growth and alias resolution emitted as target-independent LLVM IR.
//
// A list is tag 6 and its header is [len][cap][elem0]...  Growing it allocates
// a replacement object, exactly like dict and set growth. Because a Python name
// or container may still hold the old tagged pointer, growth marks the old
// header as superseded and links it to the replacement:
//
//	superseded list: [len = -1][replacement tagged list pointer]
//
// Real lengths are never negative, so the negative length is an unambiguous
// marker. scute_list_resolve follows a chain of such records and returns the
// live tagged pointer. Every helper that reads a list header resolves it first,
// so aliases and lists nested inside other containers keep observing the live
// object without rewriting every owner.
//
// The same resolver is safe on a tuple: a tuple header is [len][elem0]..., its
// length is non-negative and is never mistaken for a marker, so it is returned
// unchanged. Sequence helpers that accept either list or tuple therefore call
// the resolver unconditionally.

// emitListAliasSupport emits the resolver used by every list entry point.
func (e *emitter) emitListAliasSupport() {
	fmt.Fprintf(&e.out, `define internal i64 @scute_list_resolve(i64 %%value) {
entry:
  br label %%loop
loop:
  %%current = phi i64 [ %%value, %%entry ], [ %%next, %%forward ]
  %%addr = and i64 %%current, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%len = load i64, ptr %%ptr
  %%moved = icmp slt i64 %%len, 0
  br i1 %%moved, label %%forward, label %%done
forward:
  %%linkp = getelementptr i64, ptr %%ptr, i64 1
  %%next = load i64, ptr %%linkp
  br label %%loop
done:
  ret i64 %%current
}

`)
}
