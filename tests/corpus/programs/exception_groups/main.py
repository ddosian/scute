"""Validate a batch of records and report all failures with exception groups.

Validation collects every problem instead of stopping at the first one, raises
an ExceptionGroup, and handles the individual kinds with except* clauses.
"""


class ValidationError(Exception):
    pass


class MissingField(ValidationError):
    def __init__(self, record_id, field):
        super().__init__(f"record {record_id}: missing {field}")
        self.record_id = record_id
        self.field = field


class RangeError(ValidationError):
    def __init__(self, record_id, field, value):
        super().__init__(f"record {record_id}: {field}={value} out of range")
        self.record_id = record_id
        self.field = field
        self.value = value


RECORDS = [
    {"id": 1, "name": "alpha", "score": 88},
    {"id": 2, "name": "", "score": 91},
    {"id": 3, "name": "gamma", "score": 140},
    {"id": 4, "score": 72},
    {"id": 5, "name": "epsilon", "score": -4},
    {"id": 6, "name": "zeta", "score": 100},
]


def validate(records):
    errors = []
    valid = []
    for record in records:
        record_id = record.get("id", -1)
        ok = True
        if "name" not in record:
            errors.append(MissingField(record_id, "name"))
            ok = False
        elif len(record["name"].strip()) == 0:
            errors.append(MissingField(record_id, "name"))
            ok = False
        if "score" not in record:
            errors.append(MissingField(record_id, "score"))
            ok = False
        elif record["score"] < 0 or record["score"] > 100:
            errors.append(RangeError(record_id, "score", record["score"]))
            ok = False
        if ok:
            valid.append(record)
    if errors:
        raise ExceptionGroup("validation failed", errors)
    return valid


try:
    accepted = validate(RECORDS)
    print("accepted:", len(accepted))
except* MissingField as group:
    print("missing fields:", len(group.exceptions))
    for error in group.exceptions:
        print(" ", error.record_id, error.field, str(error))
except* RangeError as group:
    print("range errors:", len(group.exceptions))
    for error in group.exceptions:
        print(" ", error.record_id, error.field, error.value, str(error))

try:
    validate(RECORDS)
except ExceptionGroup as group:
    print("group message:", group.message)
    print("group size:", len(group.exceptions))
    kinds = []
    for error in group.exceptions:
        kinds.append(type(error).__name__)
    print("kinds:", kinds)
    print("all validation:", [isinstance(error, ValidationError) for error in group.exceptions])
    group.add_note("source: embedded batch")
    print("notes:", group.__notes__)

try:
    try:
        raise ExceptionGroup("mixed", [ValueError("bad"), TypeError("wrong"), KeyError("k")])
    except* ValueError as group:
        print("value subgroup:", len(group.exceptions), str(group.exceptions[0]))
    except* (TypeError, KeyError) as group:
        print("rest matched:", len(group.exceptions))
        print("rest names:", [type(error).__name__ for error in group.exceptions])
except ExceptionGroup as leftover:
    print("unexpected leftover:", leftover)

try:
    validate(RECORDS[:1] + [{"id": 9, "name": "nine", "score": 99}])
except ExceptionGroup:
    print("no errors raised")
else:
    print("clean batch accepted")

print("valid subset:", [record["id"] for record in validate(RECORDS[:1])])
