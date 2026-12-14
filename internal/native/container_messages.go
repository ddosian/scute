package native

// containerMessages holds the interned error strings used by the emitted
// container helpers. Every message is registered in one fixed order so the
// generated module is deterministic.
const (
	minEmptyMessage = "ValueError: min() arg is an empty sequence"
	maxEmptyMessage = "ValueError: max() arg is an empty sequence"
)

type containerMessages struct {
	arena          string
	reprFull       string
	recursion      string
	notIterable    string
	notIterator    string
	notSubscript   string
	strIndexType   string
	indexType      string
	listIndex      string
	tupleIndex     string
	rangeIndex     string
	strIndex       string
	tupleAssign    string
	strAssign      string
	assignGeneric  string
	sliceStepZero  string
	sliceIndexType string
	appendTarget   string
	rangeZeroStep  string
	rangeArgs      string
	rangeTooLong   string
	repeatCount    string
	repeatTooLarge string
	intOverflow    string
	binaryType     string
	percentFormat  string
	unaryType      string
	membership     string
	stringMember   string
	unorderable    string
	lenInt         string
	lenBool        string
	lenNone        string
	lenFloat       string
	lenIterator    string
	iteratorRepr   string
	unpackInt      string
	unpackBool     string
	unpackNone     string
	unpackFloat    string
	unpackSlice    string
	unpackOther    string
	notEnough      string
	atLeast        string
	tooMany        string
	gotValues      string
	closeParen     string

	unhashableList  string
	unhashableDict  string
	unhashableSet   string
	unhashableSlice string
	notObject       string
	keyError        string
	setSubscript    string
	setAssign       string
	setDelete       string
	tupleDelete     string
	strDelete       string
	deleteGeneric   string
	sliceDelete     string
	sliceLength     string
	sliceSource     string
	listDelete      string

	formatSpec         string
	dictChanged        string
	setChanged         string
	orderRecursion     string
	notCallable        string
	indirectSig        string
	indirectArity      string
	missingArgs        string
	dupKeyword         string
	missingKeywordOnly string
	unexpectedKeyword  string
	mappingArg         string
	keywordString      string
	closureMissing     string
	unboundCell        string
	intArgument        string
	floatArgument      string
	intLiteral         string
	floatLiteral       string
	floatLimited       string
	intNaN             string
	intInfinity        string

	minEmpty       string
	maxEmpty       string
	absType        string
	reversedType   string
	enumerateStart string

	// Introspection (P7.11).
	isinstanceArgument string
	issubclassArgument string
	issubclassTuple    string
	attributeName      string
	varsArgument       string
	dirArgument        string
	classAssign        string
	dictAssign         string
	typeDictAssign     string
	typeReadonly       string
	typeReadonlyDelete string

	notAType           string
	attrMissing        string
	attrTarget         string
	typeUnsupported    string
	propertyGetter     string
	propertySetter     string
	propertyDeleter    string
	propertyArity      string
	slotUnset          string
	slotsType          string
	slotsConflict      string
	slotsBanned        string
	slotsNoDict        string
	descriptorGet      string
	descriptorSet      string
	hookRecursion      string
	mroConflict        string
	layoutConflict     string
	superType          string
	superObject        string
	superNoArgs        string
	superNoCell        string
	boundMethodTarget  string
	boundMethodRepr    string
	classInitValue     string
	classArgs          string
	instanceRepr       string
	instanceReprResult string
	exceptionCatchType string
	withExitProtocol   string
	withEnterProtocol  string

	genAttr string

	bigOperand       string
	bigDivZero       string
	bigShiftNegative string
	bigShiftTooLarge string
	bigPowNegative   string
	bigPowTooLarge   string
	bigFloatTooLarge string
	rangeArgBig      string

	intDivOverflow      string
	floatDivZero        string
	zeroToNegativePower string
	floatPowOverflow    string

	// Operator-hook diagnostics (P7.10). A dunder that returns the wrong type
	// is an explicit error, exactly as CPython reports it.
	dunderBool         string
	dunderLen          string
	dunderLenNegative  string
	dunderInt          string
	dunderFloat        string
	unhashableInstance string
	dunderHash         string
	instanceLen        string
	dunderIter         string

	// Metaclasses and class hooks (P7.09).
	metaclassConflict    string
	metaclassType        string
	basesType            string
	typeName             string
	typeNamespace        string
	typeNewArgs          string
	metaclassCallArgs    string
	initReturn           string
	initSubclassKeywords string
	prepareMapping       string
	metaclassCallHook    string
	classHeaderStar      string
}

func (e *emitter) containerMessages() containerMessages {
	return containerMessages{
		arena:          e.str("MemoryError: memory allocation failed"),
		reprFull:       e.str("MemoryError: representation buffer exhausted (1 MiB)"),
		recursion:      e.str("RecursionError: maximum recursion depth exceeded while getting the repr of an object"),
		notIterable:    e.str("TypeError: object is not iterable"),
		notIterator:    e.str("TypeError: object is not an iterator"),
		notSubscript:   e.str("TypeError: object is not subscriptable"),
		strIndexType:   e.str("TypeError: string indices must be integers"),
		indexType:      e.str("TypeError: sequence index must be an integer"),
		listIndex:      e.str("IndexError: list index out of range"),
		tupleIndex:     e.str("IndexError: tuple index out of range"),
		rangeIndex:     e.str("IndexError: range object index out of range"),
		strIndex:       e.str("IndexError: string index out of range"),
		tupleAssign:    e.str("TypeError: 'tuple' object does not support item assignment"),
		strAssign:      e.str("TypeError: 'str' object does not support item assignment"),
		assignGeneric:  e.str("TypeError: object does not support item assignment"),
		sliceStepZero:  e.str("ValueError: slice step cannot be zero"),
		sliceIndexType: e.str("TypeError: slice indices must be integers or None or have an __index__ method"),
		appendTarget:   e.str("TypeError: LIST_APPEND target is not a list"),
		rangeZeroStep:  e.str("ValueError: range() arg 3 must not be zero"),
		rangeArgs:      e.str("TypeError: range() arguments must be integers"),
		rangeTooLong:   e.str("OverflowError: range length exceeds the supported integer range"),
		repeatCount:    e.str("TypeError: cannot multiply sequence by a non-integer"),
		repeatTooLarge: e.str("OverflowError: sequence repetition is too large"),
		intOverflow:    e.str("OverflowError: integer overflow"),
		binaryType:     e.str("TypeError: unsupported operand type(s) for arithmetic"),
		percentFormat:  e.str("NotImplementedError: percent string formatting is not supported yet"),
		unaryType:      e.str("TypeError: bad operand type for unary operator"),
		membership:     e.str("TypeError: argument is not iterable"),
		stringMember:   e.str("TypeError: 'in <string>' requires string as left operand"),
		unorderable:    e.str("TypeError: unorderable types"),
		lenInt:         e.str("TypeError: object of type 'int' has no len()"),
		lenBool:        e.str("TypeError: object of type 'bool' has no len()"),
		lenNone:        e.str("TypeError: object of type 'NoneType' has no len()"),
		lenFloat:       e.str("TypeError: object of type 'float' has no len()"),
		lenIterator:    e.str("TypeError: object of type 'iterator' has no len()"),
		iteratorRepr:   e.str("TypeError: iterator repr is not supported yet"),
		unpackInt:      e.str("TypeError: cannot unpack non-iterable int object"),
		unpackBool:     e.str("TypeError: cannot unpack non-iterable bool object"),
		unpackNone:     e.str("TypeError: cannot unpack non-iterable NoneType object"),
		unpackFloat:    e.str("TypeError: cannot unpack non-iterable float object"),
		unpackSlice:    e.str("TypeError: cannot unpack non-iterable slice object"),
		unpackOther:    e.str("TypeError: cannot unpack non-iterable object"),
		notEnough:      e.str("ValueError: not enough values to unpack (expected "),
		atLeast:        e.str("ValueError: not enough values to unpack (expected at least "),
		tooMany:        e.str("ValueError: too many values to unpack (expected "),
		gotValues:      e.str(", got "),
		closeParen:     e.str(")"),

		unhashableList:  e.str("TypeError: unhashable type: 'list'"),
		unhashableDict:  e.str("TypeError: unhashable type: 'dict'"),
		unhashableSet:   e.str("TypeError: unhashable type: 'set'"),
		unhashableSlice: e.str("TypeError: unhashable type: 'slice'"),
		notObject:       e.str("TypeError: value is not a supported runtime object"),
		keyError:        e.str("KeyError: "),
		setSubscript:    e.str("TypeError: 'set' object is not subscriptable"),
		setAssign:       e.str("TypeError: 'set' object does not support item assignment"),
		setDelete:       e.str("TypeError: 'set' object does not support item deletion"),
		tupleDelete:     e.str("TypeError: 'tuple' object doesn't support item deletion"),
		strDelete:       e.str("TypeError: 'str' object doesn't support item deletion"),
		deleteGeneric:   e.str("TypeError: object doesn't support item deletion"),
		sliceDelete:     e.str("TypeError: slice deletion is not supported yet"),
		sliceLength:     e.str("ValueError: attempt to assign sequence to an extended slice of a different size"),
		sliceSource:     e.str("TypeError: can only assign an iterable"),
		listDelete:      e.str("IndexError: list assignment index out of range"),

		formatSpec:         e.str("NotImplementedError: format specifications are not supported yet"),
		dictChanged:        e.str("RuntimeError: dictionary changed size during iteration"),
		setChanged:         e.str("RuntimeError: Set changed size during iteration"),
		orderRecursion:     e.str("RecursionError: maximum recursion depth exceeded while comparing containers"),
		notCallable:        e.str("TypeError: object is not callable"),
		indirectSig:        e.str("TypeError: indirect calls to functions with defaults, keyword-only parameters or varargs are not supported yet"),
		indirectArity:      e.str("TypeError: function called with the wrong number of positional arguments"),
		missingArgs:        e.str("TypeError: function missing required positional arguments"),
		dupKeyword:         e.str("TypeError: function got multiple values for a parameter"),
		missingKeywordOnly: e.str("TypeError: function missing required keyword-only argument"),
		unexpectedKeyword:  e.str("TypeError: function got an unexpected keyword argument"),
		mappingArg:         e.str("TypeError: argument after ** must be a mapping"),
		keywordString:      e.str("TypeError: keywords must be strings"),
		closureMissing:     e.str("RuntimeError: closure environment is missing"),
		unboundCell:        e.str("NameError: free variable referenced before assignment"),
		intArgument:        e.str("TypeError: int() argument must be a string or a real number"),
		floatArgument:      e.str("TypeError: float() argument must be a string or a real number"),
		intLiteral:         e.str("ValueError: invalid literal for int() with base 10"),
		floatLiteral:       e.str("ValueError: could not convert string to float"),
		floatLimited:       e.str("ValueError: float() string parsing supports at most 15 significant digits and exponents in [-22, 22]"),
		intNaN:             e.str("ValueError: cannot convert float NaN to integer"),
		intInfinity:        e.str("OverflowError: cannot convert float infinity to integer"),

		minEmpty:       e.str(minEmptyMessage),
		maxEmpty:       e.str(maxEmptyMessage),
		absType:        e.str("TypeError: bad operand type for abs()"),
		reversedType:   e.str("TypeError: argument to reversed() must be a sequence"),
		enumerateStart: e.str("TypeError: enumerate() start must be an integer"),

		isinstanceArgument: e.str("TypeError: isinstance() arg 2 must be a type or tuple of types"),
		issubclassArgument: e.str("TypeError: issubclass() arg 1 must be a class"),
		issubclassTuple:    e.str("TypeError: issubclass() arg 2 must be a class or tuple of classes"),
		attributeName:      e.str("TypeError: attribute name must be string"),
		varsArgument:       e.str("TypeError: vars() argument must have __dict__ attribute"),
		dirArgument:        e.str("TypeError: dir() argument must be an instance or type"),
		classAssign:        e.str("TypeError: assigning __class__ is not supported yet"),
		dictAssign:         e.str("TypeError: __dict__ must be set to a dictionary"),
		typeDictAssign:     e.str("AttributeError: attribute '__dict__' of 'type' objects is not writable"),
		typeReadonly:       e.str("TypeError: cannot set attributes of a built-in type"),
		typeReadonlyDelete: e.str("TypeError: cannot delete attributes of a built-in type"),

		notAType:           e.str("TypeError: base is not a type"),
		attrMissing:        e.str("AttributeError: attribute not found"),
		attrTarget:         e.str("TypeError: object does not support attribute access"),
		typeUnsupported:    e.str("TypeError: type() is not supported for this value yet"),
		propertyGetter:     e.str("AttributeError: property has no getter"),
		propertySetter:     e.str("AttributeError: property has no setter"),
		propertyDeleter:    e.str("AttributeError: property has no deleter"),
		propertyArity:      e.str("TypeError: property accessor called with the wrong number of arguments"),
		slotUnset:          e.str("AttributeError: slot attribute is not set"),
		slotsType:          e.str("TypeError: __slots__ must be a list or tuple of strings"),
		slotsConflict:      e.str("ValueError: __slots__ name conflicts with a class variable"),
		slotsBanned:        e.str("TypeError: __slots__ '__dict__' and '__weakref__' are not supported yet"),
		slotsNoDict:        e.str("AttributeError: object has no __dict__ because its class defines __slots__"),
		descriptorGet:      e.str("TypeError: descriptor __get__ is not callable"),
		descriptorSet:      e.str("AttributeError: attribute is read-only"),
		hookRecursion:      e.str("RecursionError: maximum recursion depth exceeded in attribute hooks"),
		mroConflict:        e.str("TypeError: cannot create a consistent method resolution order (MRO) for bases"),
		layoutConflict:     e.str("TypeError: multiple bases have instance lay-out conflict"),
		superType:          e.str("TypeError: super() argument 1 must be a type"),
		superObject:        e.str("TypeError: super(type, obj): obj must be an instance or subtype of type"),
		superNoArgs:        e.str("RuntimeError: super(): no arguments"),
		superNoCell:        e.str("RuntimeError: super(): __class__ cell not found"),
		boundMethodTarget:  e.str("TypeError: bound method target is not a function"),
		boundMethodRepr:    e.str("TypeError: repr of a bound method is not supported yet (P7.11)"),
		classInitValue:     e.str("TypeError: __init__() should return None, not another value"),
		classArgs:          e.str("TypeError: class takes no arguments"),
		instanceRepr:       e.str("TypeError: repr of an instance without __repr__/__str__ is not supported yet"),
		instanceReprResult: e.str("TypeError: __repr__/__str__ must return a string"),
		exceptionCatchType: e.str("TypeError: catching classes that do not inherit from BaseException is not allowed"),
		withExitProtocol:   e.str("TypeError: object does not support the context manager protocol (missed __exit__ method)"),
		withEnterProtocol:  e.str("TypeError: object does not support the context manager protocol (missed __enter__ method)"),

		genAttr: e.str("AttributeError: generator attribute is not supported yet"),

		bigOperand:          e.str("TypeError: unsupported operand type for big integer arithmetic"),
		bigDivZero:          e.str("ZeroDivisionError: integer division or modulo by zero"),
		bigShiftNegative:    e.str("ValueError: negative shift count"),
		bigShiftTooLarge:    e.str("OverflowError: shift count is too large"),
		bigPowNegative:      e.str("OverflowError: negative big integer power"),
		bigPowTooLarge:      e.str("OverflowError: big integer power result is too large"),
		bigFloatTooLarge:    e.str("OverflowError: int too large to convert to float"),
		rangeArgBig:         e.str("OverflowError: range() argument does not fit the native integer range"),
		intDivOverflow:      e.str("OverflowError: integer division result too large for a float"),
		floatDivZero:        e.str("ZeroDivisionError: division by zero"),
		zeroToNegativePower: e.str("ZeroDivisionError: zero to a negative power"),
		floatPowOverflow:    e.str("OverflowError: float power result too large"),

		dunderBool:         e.str("TypeError: __bool__ should return bool"),
		dunderLen:          e.str("TypeError: __len__() should return an integer"),
		dunderLenNegative:  e.str("ValueError: __len__() should return >= 0"),
		dunderInt:          e.str("TypeError: __int__ and __index__ should return an integer"),
		dunderFloat:        e.str("TypeError: __float__ should return a float"),
		unhashableInstance: e.str("TypeError: unhashable type: instance whose __hash__ is None"),
		dunderHash:         e.str("TypeError: __hash__ method should return an integer"),
		instanceLen:        e.str("TypeError: object has no len()"),
		dunderIter:         e.str("TypeError: __iter__ returned a non-iterator"),

		metaclassConflict:    e.str("TypeError: metaclass conflict: the metaclass of a derived class must be a (non-strict) subclass of the metaclasses of all its bases"),
		metaclassType:        e.str("TypeError: metaclass must be a type"),
		basesType:            e.str("TypeError: bases must be a tuple of classes"),
		typeName:             e.str("TypeError: type name must be a string"),
		typeNamespace:        e.str("TypeError: class namespace must be a dictionary"),
		typeNewArgs:          e.str("TypeError: type.__new__() takes exactly 4 arguments"),
		metaclassCallArgs:    e.str("TypeError: type.__new__() takes exactly 3 arguments"),
		initReturn:           e.str("TypeError: __init__() should return None, not another value"),
		initSubclassKeywords: e.str("TypeError: object.__init_subclass__() takes no keyword arguments"),
		prepareMapping:       e.str("TypeError: __prepare__ must return a dictionary"),
		metaclassCallHook:    e.str("NotImplementedError: a metaclass __call__ hook is not supported yet"),
		classHeaderStar:      e.str("native: class-header *args/**kwargs are not supported yet"),
	}
}
