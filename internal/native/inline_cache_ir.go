package native

import (
	"fmt"

	"github.com/ddosian/scute/internal/ir"
)

// Inline caches for attribute and dictionary subscript reads.
//
// Every eligible LOAD_ATTR and LOAD_ITEM site gets a monomorphic, per-site
// cache stored in a six-word global array. A cache entry is valid only while
// the global @.scute_inline_cache_epoch matches the epoch recorded when the
// entry was populated. Every mutation that can change a lookup result bumps
// that epoch: dictionary put/delete/clear, replacing an instance/exception
// __dict__, and slot writes. Class dictionary mutation, monkey patching,
// module attribute changes and instance attribute changes all go through those
// helpers, so a cached entry can never survive a change that would alter the
// slow path. Globals are already compiled to direct per-name slots and need no
// indirect cache.
//
// Attribute cache layout (fields of the [6 x i64] array):
//
//	[0] epoch when populated (0 means never populated)
//	[1] receiver kind (instance, type or module)
//	[2] receiver tagged value
//	[3] receiver type for instances, 0 otherwise
//	[4] action (0 plain value, 1 bind function to receiver)
//	[5] cached value
//
// Only results that are identical to the slow path are cached: plain class or
// instance values, raw functions on classes, bound-method components for
// instance functions, and plain module attributes. Data descriptors
// (properties, slots, user descriptors), classmethod/staticmethod wrappers,
// __getattribute__ hooks, missing attributes and __getattr__ results always
// take the existing slow path. The fill helper recomputes eligibility after the
// slow path and leaves the cache untouched unless the fast path reproduces the
// same result.
//
// Subscript cache layout:
//
//	[0] epoch when populated
//	[1] dictionary tagged value
//	[2] exact key value
//	[3] value
//
// Only dict lookups with primitive, side-effect-free keys (int, bool, None and
// str) are cached, and the fast path requires the exact same tagged container
// and key. Equal objects reached through a fresh string allocation miss and
// fall back to the slow path.

const (
	icFieldVersion = 0
	icFieldKind    = 1
	icFieldObj     = 2
	icFieldType    = 3
	icFieldAction  = 4
	icFieldValue   = 5

	icFieldItemDict  = 1
	icFieldItemKey   = 2
	icFieldItemValue = 3

	icActionPlain = 0
	icActionBind  = 1
)

// newInlineCache allocates a deterministic per-site cache global.
func (e *emitter) newInlineCache() string {
	name := fmt.Sprintf("@.ic%d", e.icCount)
	e.icCount++
	e.icSlots = append(e.icSlots, name)
	return name
}

func (e *emitter) icFieldAddress(cache string, field int) string {
	address := e.temp()
	e.line("  %s = getelementptr [6 x i64], ptr %s, i64 0, i64 %d", address, cache, field)
	return address
}

func (e *emitter) icLoadField(cache string, field int) string {
	address := e.icFieldAddress(cache, field)
	value := e.temp()
	e.line("  %s = load i64, ptr %s", value, address)
	return value
}

func (e *emitter) icStoreField(cache string, field int, value string) {
	address := e.icFieldAddress(cache, field)
	e.line("  store i64 %s, ptr %s", value, address)
}

// cacheableAttrName excludes the special names scute_attr_get resolves before
// ordinary class/module lookup. They stay on the slow path.
func cacheableAttrName(name string) bool {
	switch name {
	case "__dict__", "__class__", "__mro__", "closed":
		return false
	}
	return true
}

// emitCachedAttrLoad emits a per-site monomorphic inline cache around
// scute_attr_get. Hits avoid the MRO walk, descriptor classification and
// instance/module dictionary scans; misses call the existing slow path and then
// ask the fill helper to populate the cache when the result is cacheable.
func (e *emitter) emitCachedAttrLoad(instr *ir.Instruction, receiver, key string) {
	loaded, _ := e.loadCachedAttrValue(receiver, key)
	e.assign(instr, "i64 "+loaded)
}

// loadCachedAttrValue emits the inline-cached attribute lookup and returns the
// SSA value holding its result together with the merge block label where the
// caller continues. The extra label lets callers with their own merge phis use
// the actual predecessor rather than the pre-cache block name.
func (e *emitter) loadCachedAttrValue(receiver, key string) (string, string) {
	cache := e.newInlineCache()

	version := e.icLoadField(cache, icFieldVersion)
	epoch := e.temp()
	e.line("  %s = load i64, ptr @.scute_inline_cache_epoch", epoch)
	versionHit := e.temp()
	e.line("  %s = icmp eq i64 %s, %s", versionHit, version, epoch)
	checkLabel := e.label("attr_ic_check")
	missLabel := e.label("attr_ic_miss")
	e.line("  br i1 %s, label %%%s, label %%%s", versionHit, checkLabel, missLabel)

	e.line("%s:", checkLabel)
	cachedObj := e.icLoadField(cache, icFieldObj)
	objHit := e.temp()
	e.line("  %s = icmp eq i64 %s, %s", objHit, cachedObj, receiver)
	kindCheck := e.label("attr_ic_kind")
	e.line("  br i1 %s, label %%%s, label %%%s", objHit, kindCheck, missLabel)

	e.line("%s:", kindCheck)
	tag := e.temp()
	e.line("  %s = and i64 %s, 7", tag, receiver)
	isObj := e.temp()
	e.line("  %s = icmp eq i64 %s, 0", isObj, tag)
	loadKind := e.label("attr_ic_loadkind")
	e.line("  br i1 %s, label %%%s, label %%%s", isObj, loadKind, missLabel)

	e.line("%s:", loadKind)
	receiverAddr := e.temp()
	e.line("  %s = and i64 %s, -8", receiverAddr, receiver)
	receiverPtr := e.temp()
	e.line("  %s = inttoptr i64 %s to ptr", receiverPtr, receiverAddr)
	currentKind := e.temp()
	e.line("  %s = load i64, ptr %s", currentKind, receiverPtr)
	cachedKind := e.icLoadField(cache, icFieldKind)
	kindHit := e.temp()
	e.line("  %s = icmp eq i64 %s, %s", kindHit, currentKind, cachedKind)
	typeCheck := e.label("attr_ic_typecheck")
	e.line("  br i1 %s, label %%%s, label %%%s", kindHit, typeCheck, missLabel)

	e.line("%s:", typeCheck)
	isInstance := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isInstance, cachedKind, containerKindInstance)
	typeLookup := e.label("attr_ic_insttype")
	ready := e.label("attr_ic_ready")
	e.line("  br i1 %s, label %%%s, label %%%s", isInstance, typeLookup, ready)

	e.line("%s:", typeLookup)
	typeAddress := e.temp()
	e.line("  %s = getelementptr i64, ptr %s, i64 1", typeAddress, receiverPtr)
	currentType := e.temp()
	e.line("  %s = load i64, ptr %s", currentType, typeAddress)
	cachedType := e.icLoadField(cache, icFieldType)
	typeHit := e.temp()
	e.line("  %s = icmp eq i64 %s, %s", typeHit, currentType, cachedType)
	e.line("  br i1 %s, label %%%s, label %%%s", typeHit, ready, missLabel)

	e.line("%s:", ready)
	action := e.icLoadField(cache, icFieldAction)
	value := e.icLoadField(cache, icFieldValue)
	isBind := e.temp()
	e.line("  %s = icmp eq i64 %s, %d", isBind, action, icActionBind)
	bindLabel := e.label("attr_ic_bind")
	plainLabel := e.label("attr_ic_plain")
	e.line("  br i1 %s, label %%%s, label %%%s", isBind, bindLabel, plainLabel)

	e.line("%s:", bindLabel)
	bound := e.temp()
	e.line("  %s = call i64 @scute_bound_method_new(i64 %s, i64 %s)", bound, value, receiver)
	done := e.label("attr_ic_done")
	e.line("  br label %%%s", done)

	e.line("%s:", plainLabel)
	e.line("  br label %%%s", done)

	e.line("%s:", missLabel)
	slow := e.temp()
	e.line("  %s = call i64 @scute_attr_get(i64 %s, i64 %s)", slow, receiver, key)
	e.line("  call void @scute_attr_ic_fill(i64 %s, i64 %s, ptr %s)", receiver, key, cache)
	e.line("  br label %%%s", done)

	e.line("%s:", done)
	loaded := e.temp()
	e.line("  %s = phi i64 [ %s, %%%s ], [ %s, %%%s ], [ %s, %%%s ]",
		loaded, bound, bindLabel, value, plainLabel, slow, missLabel)
	return loaded, done
}

// emitCachedItemLoad emits a per-site monomorphic cache around scute_item_get.
// The fast path validates the epoch, container and exact key; misses keep the
// existing helper and populate only cacheable dictionary lookups.
func (e *emitter) emitCachedItemLoad(instr *ir.Instruction, container, index string) {
	cache := e.newInlineCache()

	version := e.icLoadField(cache, icFieldVersion)
	epoch := e.temp()
	e.line("  %s = load i64, ptr @.scute_inline_cache_epoch", epoch)
	versionHit := e.temp()
	e.line("  %s = icmp eq i64 %s, %s", versionHit, version, epoch)
	checkLabel := e.label("item_ic_check")
	missLabel := e.label("item_ic_miss")
	e.line("  br i1 %s, label %%%s, label %%%s", versionHit, checkLabel, missLabel)

	e.line("%s:", checkLabel)
	cachedContainer := e.icLoadField(cache, icFieldItemDict)
	containerHit := e.temp()
	e.line("  %s = icmp eq i64 %s, %s", containerHit, cachedContainer, container)
	keyCheck := e.label("item_ic_key")
	e.line("  br i1 %s, label %%%s, label %%%s", containerHit, keyCheck, missLabel)

	e.line("%s:", keyCheck)
	cachedKey := e.icLoadField(cache, icFieldItemKey)
	keyHit := e.temp()
	e.line("  %s = icmp eq i64 %s, %s", keyHit, cachedKey, index)
	hitLabel := e.label("item_ic_hit")
	e.line("  br i1 %s, label %%%s, label %%%s", keyHit, hitLabel, missLabel)

	e.line("%s:", hitLabel)
	value := e.icLoadField(cache, icFieldItemValue)
	done := e.label("item_ic_done")
	e.line("  br label %%%s", done)

	e.line("%s:", missLabel)
	slow := e.temp()
	e.line("  %s = call i64 @scute_item_get(i64 %s, i64 %s)", slow, container, index)
	e.line("  call void @scute_item_ic_fill(i64 %s, i64 %s, ptr %s)", container, index, cache)
	e.line("  br label %%%s", done)

	e.line("%s:", done)
	loaded := e.temp()
	e.line("  %s = phi i64 [ %s, %%%s ], [ %s, %%%s ]", loaded, value, hitLabel, slow, missLabel)
	e.assign(instr, "i64 "+loaded)
}

// emitInlineCacheSupport emits the fill helpers for attribute and subscript
// caches. Fill runs only after a slow-path miss, recomputes whether the result
// is fast-path-eligible and records the current epoch.
func (e *emitter) emitInlineCacheSupport() {
	fmt.Fprintf(&e.out, `; scute_attr_ic_fill populates a per-site attribute cache after a slow lookup.
define internal void @scute_attr_ic_fill(i64 %%obj, i64 %%key, ptr %%cache) {
entry:
  %%gakeyp = ptrtoint ptr %s to i64
  %%gakey = or i64 %%gakeyp, %d
  %%outval = alloca i64
  %%outaction = alloca i64
  %%outtype = alloca i64
  store i64 0, ptr %%outtype
  %%pending = load i64, ptr @.scute_pending_exception
  %%raised = icmp ne i64 %%pending, 0
  br i1 %%raised, label %%ret, label %%tagcheck
tagcheck:
  %%tag = and i64 %%obj, 7
  %%isobj = icmp eq i64 %%tag, 0
  br i1 %%isobj, label %%kindload, label %%ret
kindload:
  %%addr = and i64 %%obj, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isinst = icmp eq i64 %%kind, %d
  br i1 %%isinst, label %%instance, label %%checktype
checktype:
  %%istype = icmp eq i64 %%kind, %d
  br i1 %%istype, label %%type_recv, label %%checkmodule
checkmodule:
  %%ismodule = icmp eq i64 %%kind, %d
  br i1 %%ismodule, label %%module_recv, label %%ret
instance:
  %%tp = getelementptr i64, ptr %%ptr, i64 1
  %%type = load i64, ptr %%tp
  %%gap = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%gakey)
  %%gafound = extractvalue { i64, i64 } %%gap, 0
  %%hasga = icmp ne i64 %%gafound, 0
  br i1 %%hasga, label %%ret, label %%inst_lookup
inst_lookup:
  %%pair = call { i64, i64 } @scute_type_lookup_optional(i64 %%type, i64 %%key)
  %%found = extractvalue { i64, i64 } %%pair, 0
  %%classval = extractvalue { i64, i64 } %%pair, 1
  %%has = icmp ne i64 %%found, 0
  br i1 %%has, label %%inst_class, label %%inst_dict_only
inst_class:
  %%dk = call i64 @scute_descriptor_kind(i64 %%classval)
  %%isdata = icmp eq i64 %%dk, 1
  br i1 %%isdata, label %%ret, label %%inst_check_dict
inst_check_dict:
  %%dp = getelementptr i64, ptr %%ptr, i64 2
  %%rawdict = load i64, ptr %%dp
  %%nodict = icmp eq i64 %%rawdict, 0
  br i1 %%nodict, label %%inst_no_dict, label %%inst_dict_find
inst_dict_find:
  %%live = call i64 @scute_resolve_boxed(i64 %%rawdict)
  %%idx = call i64 @scute_dict_find_index(i64 %%live, i64 %%key)
  %%missing = icmp slt i64 %%idx, 0
  br i1 %%missing, label %%inst_no_dict, label %%inst_dict_value
inst_dict_value:
  %%ival = call i64 @scute_dict_value_at(i64 %%live, i64 %%idx)
  store i64 0, ptr %%outaction
  store i64 %%ival, ptr %%outval
  store i64 %%type, ptr %%outtype
  br label %%finalize
inst_no_dict:
  %%isnondata = icmp eq i64 %%dk, 2
  br i1 %%isnondata, label %%inst_nondata, label %%inst_class_plain
inst_class_plain:
  store i64 0, ptr %%outaction
  store i64 %%classval, ptr %%outval
  store i64 %%type, ptr %%outtype
  br label %%finalize
inst_nondata:
  %%ctag = and i64 %%classval, 7
  %%cobj = icmp eq i64 %%ctag, 0
  br i1 %%cobj, label %%inst_nondata_kind, label %%ret
inst_nondata_kind:
  %%caddr = and i64 %%classval, -8
  %%cptrptr = inttoptr i64 %%caddr to ptr
  %%ckind = load i64, ptr %%cptrptr
  %%isfunc = icmp eq i64 %%ckind, %d
  br i1 %%isfunc, label %%inst_bind, label %%ret
inst_bind:
  store i64 1, ptr %%outaction
  store i64 %%classval, ptr %%outval
  store i64 %%type, ptr %%outtype
  br label %%finalize
inst_dict_only:
  %%idp = getelementptr i64, ptr %%ptr, i64 2
  %%irawdict = load i64, ptr %%idp
  %%inodict = icmp eq i64 %%irawdict, 0
  br i1 %%inodict, label %%ret, label %%inst_only_find
inst_only_find:
  %%ilive = call i64 @scute_resolve_boxed(i64 %%irawdict)
  %%iidx = call i64 @scute_dict_find_index(i64 %%ilive, i64 %%key)
  %%imissing = icmp slt i64 %%iidx, 0
  br i1 %%imissing, label %%ret, label %%inst_only_value
inst_only_value:
  %%ionlyval = call i64 @scute_dict_value_at(i64 %%ilive, i64 %%iidx)
  store i64 0, ptr %%outaction
  store i64 %%ionlyval, ptr %%outval
  store i64 %%type, ptr %%outtype
  br label %%finalize
type_recv:
  %%tpair = call { i64, i64 } @scute_type_lookup_optional(i64 %%obj, i64 %%key)
  %%tfound = extractvalue { i64, i64 } %%tpair, 0
  %%tval = extractvalue { i64, i64 } %%tpair, 1
  %%thas = icmp ne i64 %%tfound, 0
  br i1 %%thas, label %%type_found, label %%ret
type_found:
  %%tdk = call i64 @scute_descriptor_kind(i64 %%tval)
  %%tplain = icmp eq i64 %%tdk, 0
  br i1 %%tplain, label %%type_plain, label %%type_check_nondata
type_plain:
  store i64 0, ptr %%outaction
  store i64 %%tval, ptr %%outval
  store i64 0, ptr %%outtype
  br label %%finalize
type_check_nondata:
  %%tnondata = icmp eq i64 %%tdk, 2
  br i1 %%tnondata, label %%type_nondata, label %%ret
type_nondata:
  %%ttag = and i64 %%tval, 7
  %%ttagok = icmp eq i64 %%ttag, 0
  br i1 %%ttagok, label %%type_nondata_kind, label %%ret
type_nondata_kind:
  %%taddr = and i64 %%tval, -8
  %%tptr = inttoptr i64 %%taddr to ptr
  %%tkind = load i64, ptr %%tptr
  %%tisfunc = icmp eq i64 %%tkind, %d
  br i1 %%tisfunc, label %%type_func, label %%ret
type_func:
  store i64 0, ptr %%outaction
  store i64 %%tval, ptr %%outval
  store i64 0, ptr %%outtype
  br label %%finalize
module_recv:
  %%mdp = getelementptr i64, ptr %%ptr, i64 2
  %%mraw = load i64, ptr %%mdp
  %%mlive = call i64 @scute_resolve_boxed(i64 %%mraw)
  %%midx = call i64 @scute_dict_find_index(i64 %%mlive, i64 %%key)
  %%mmissing = icmp slt i64 %%midx, 0
  br i1 %%mmissing, label %%ret, label %%module_found
module_found:
  %%mval = call i64 @scute_dict_value_at(i64 %%mlive, i64 %%midx)
  store i64 0, ptr %%outaction
  store i64 %%mval, ptr %%outval
  store i64 0, ptr %%outtype
  br label %%finalize
finalize:
  %%epoch = load i64, ptr @.scute_inline_cache_epoch
  %%vp = getelementptr i64, ptr %%cache, i64 %d
  store i64 %%epoch, ptr %%vp
  %%kp = getelementptr i64, ptr %%cache, i64 %d
  store i64 %%kind, ptr %%kp
  %%op = getelementptr i64, ptr %%cache, i64 %d
  store i64 %%obj, ptr %%op
  %%tp2 = getelementptr i64, ptr %%cache, i64 %d
  %%tv = load i64, ptr %%outtype
  store i64 %%tv, ptr %%tp2
  %%ap = getelementptr i64, ptr %%cache, i64 %d
  %%av = load i64, ptr %%outaction
  store i64 %%av, ptr %%ap
  %%vp2 = getelementptr i64, ptr %%cache, i64 %d
  %%vv = load i64, ptr %%outval
  store i64 %%vv, ptr %%vp2
  ret void
ret:
  ret void
}

; scute_item_ic_fill populates a per-site subscript cache after a slow lookup.
define internal void @scute_item_ic_fill(i64 %%container, i64 %%key, ptr %%cache) {
entry:
  %%pending = load i64, ptr @.scute_pending_exception
  %%raised = icmp ne i64 %%pending, 0
  br i1 %%raised, label %%ret, label %%tagcheck
tagcheck:
  %%ctag = and i64 %%container, 7
  %%isobj = icmp eq i64 %%ctag, 0
  br i1 %%isobj, label %%keycheck, label %%ret
keycheck:
  %%ktag = and i64 %%key, 7
  %%isint = icmp eq i64 %%ktag, 1
  %%isbool = icmp eq i64 %%ktag, 2
  %%isnone = icmp eq i64 %%ktag, 3
  %%isstr = icmp eq i64 %%ktag, 4
  %%a = or i1 %%isint, %%isbool
  %%b = or i1 %%isnone, %%isstr
  %%safe = or i1 %%a, %%b
  br i1 %%safe, label %%kindcheck, label %%ret
kindcheck:
  %%resolved = call i64 @scute_resolve_boxed(i64 %%container)
  %%addr = and i64 %%resolved, -8
  %%ptr = inttoptr i64 %%addr to ptr
  %%kind = load i64, ptr %%ptr
  %%isdict = icmp eq i64 %%kind, %d
  br i1 %%isdict, label %%lookup, label %%ret
lookup:
  %%idx = call i64 @scute_dict_find_index(i64 %%resolved, i64 %%key)
  %%missing = icmp slt i64 %%idx, 0
  br i1 %%missing, label %%ret, label %%found
found:
  %%value = call i64 @scute_dict_value_at(i64 %%resolved, i64 %%idx)
  %%epoch = load i64, ptr @.scute_inline_cache_epoch
  %%vp = getelementptr i64, ptr %%cache, i64 %d
  store i64 %%epoch, ptr %%vp
  %%cp = getelementptr i64, ptr %%cache, i64 %d
  store i64 %%container, ptr %%cp
  %%kp = getelementptr i64, ptr %%cache, i64 %d
  store i64 %%key, ptr %%kp
  %%valp = getelementptr i64, ptr %%cache, i64 %d
  store i64 %%value, ptr %%valp
  ret void
ret:
  ret void
}
`,
		e.str("__getattribute__"), tagStr,
		containerKindInstance,
		containerKindType,
		containerKindModule,
		containerKindFunc,
		containerKindFunc,
		icFieldVersion, icFieldKind, icFieldObj, icFieldType, icFieldAction, icFieldValue,
		containerKindDict,
		icFieldVersion, icFieldItemDict, icFieldItemKey, icFieldItemValue)
}
