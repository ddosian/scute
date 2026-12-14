"""Parse an embedded INI configuration with comments, sections and overrides.

Values are typed (integers, booleans and strings), defaults are merged, and a
malformed line raises a custom parse error that the caller reports.
"""

CONFIG = "\n".join([
    "# service configuration",
    "[server]",
    "host = api.example.com",
    "port = 8080",
    "debug = false",
    "",
    "[limits]",
    "max_connections = 64",
    "timeout_ms = 1500",
    "retries = 3",
    "",
    "; feature flags",
    "[features]",
    "search = true",
    "export = false",
    "billing = true",
])

OVERRIDE = "\n".join([
    "[server]",
    "port = 9090",
    "debug = true",
    "",
    "[limits]",
    "timeout_ms = 2500",
])


class ConfigParseError(Exception):
    def __init__(self, line_number, message):
        super().__init__(f"line {line_number}: {message}")
        self.line_number = line_number
        self.message = message


def parse_value(text):
    if text == "true":
        return True
    if text == "false":
        return False
    negative = text.startswith("-")
    digits = text[1:] if negative else text
    if len(digits) > 0:
        numeric = True
        for character in digits:
            if character not in "0123456789":
                numeric = False
        if numeric:
            value = int(digits)
            return -value if negative else value
    return text


def parse_ini(text):
    result = {}
    section = None
    lines = text.split("\n")
    for index in range(len(lines)):
        raw = lines[index].strip()
        if raw == "" or raw.startswith("#") or raw.startswith(";"):
            continue
        if raw.startswith("[") and raw.endswith("]"):
            section = raw[1:-1].strip()
            if section == "":
                raise ConfigParseError(index + 1, "empty section name")
            if section not in result:
                result[section] = {}
            continue
        if "=" not in raw:
            raise ConfigParseError(index + 1, "expected key = value")
        pair = raw.split("=")
        key = pair[0].strip()
        value_text = "=".join(pair[1:]).strip()
        if key == "":
            raise ConfigParseError(index + 1, "empty key")
        if section is None:
            raise ConfigParseError(index + 1, "key outside section")
        result[section][key] = parse_value(value_text)
    return result


def merge_sections(base, override):
    merged = {}
    for section in base:
        copy = {}
        for key in base[section]:
            copy[key] = base[section][key]
        merged[section] = copy
    for section in override:
        if section not in merged:
            merged[section] = {}
        for key in override[section]:
            merged[section][key] = override[section][key]
    return merged


def describe(value):
    if isinstance(value, bool):
        return "bool:" + str(value)
    if isinstance(value, int):
        return "int:" + str(value)
    return "str:" + str(value)


base = parse_ini(CONFIG)
overrides = parse_ini(OVERRIDE)
config = merge_sections(base, overrides)

for section in sorted(config):
    print(f"[{section}]")
    for key in sorted(config[section]):
        value = config[section][key]
        default_value = base.get(section, {}).get(key, "<new>")
        marker = "*" if default_value != value else " "
        print(f" {marker} {key} = {value} ({describe(value)})")

limits = config["limits"]
capacity = limits["max_connections"]
timeout = limits["timeout_ms"]
budget = capacity * timeout
print("request budget ms:", budget)
print("timeout seconds:", f"{timeout / 1000:.2f}")

enabled = sorted([name for name in config["features"] if config["features"][name]])
print("enabled features:", enabled)
print("enabled count:", len(enabled))

try:
    parse_ini("[broken]\nthis line is not a pair\n")
except ConfigParseError as error:
    print("parse error:", error)
    print("line:", error.line_number, "reason:", error.message)

try:
    parse_ini("orphan = 1\n")
except ConfigParseError as error:
    print("orphan error:", error.message)

try:
    parse_ini("[empty]\n= 5\n")
except ConfigParseError as error:
    print("empty key error:", error.message)
