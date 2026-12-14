"""Merge base configuration with environment overrides.

Default and override settings are Python dictionaries; a recursive merge
produces fresh dictionaries so the JSON encoder sees plain mappings. Required
settings are validated with a custom exception, and `pathlib`'s portable
PurePosixPath derives the file name used by the deployment.
"""

import json
from pathlib import PurePosixPath as Path


def merge(base, override):
    keys = []
    for key in base:
        keys.append(key)
    for key in override:
        if key not in keys:
            keys.append(key)
    return {key: merged_value(key, base, override) for key in keys}


def merged_value(key, base, override):
    if key in base and key in override:
        if isinstance(base[key], dict) and isinstance(override[key], dict):
            return merge(base[key], override[key])
        return override[key]
    if key in override:
        return override[key]
    return base[key]


class ConfigError(Exception):
    def __init__(self, message):
        super().__init__(message)
        self.message = message


def require(mapping, key, kind):
    if key not in mapping:
        raise ConfigError("missing setting: " + key)
    value = mapping[key]
    if not isinstance(value, kind):
        raise ConfigError("setting " + key + " has the wrong type")
    return value


base = {
    "service": {"name": "api", "port": 8080, "debug": False},
    "database": {"host": "localhost", "pool": 4, "options": {"timeout": 30}},
    "features": ["search", "reports"],
}
override = {
    "service": {"port": 9090, "debug": True},
    "database": {"host": "db.internal", "options": {"ssl": True}},
    "features": ["search", "reports", "export"],
}

merged = merge(base, override)

print("service:", merged["service"]["name"], merged["service"]["port"])
print("debug:", merged["service"]["debug"])
print("database:", merged["database"]["host"], merged["database"]["pool"])
print("options:", json.dumps(merged["database"]["options"], sort_keys=True))
print("features:", merged["features"])
print("merged:", json.dumps(merged, sort_keys=True))

port = require(merged["service"], "port", int)
name = require(merged["service"], "name", str)
print("validated:", name, port)

try:
    require(merged["database"], "user", str)
except ConfigError as error:
    print("configuration error:", error)
    print("error message:", error.message)

try:
    require(merged["service"], "name", int)
except ConfigError as error:
    print("type error:", error)

canonical = json.dumps(merged, indent=2, sort_keys=True)
print(canonical)

again = json.loads(canonical)
print("loaded features:", again["features"])
print("loaded port:", again["service"]["port"])
print("loaded option count:", len(again["database"]["options"]))
print("required feature:", again["features"][2])

config_path = Path("/etc") / "scute" / "config.json"
print("config path:", config_path.as_posix())
print("file name:", config_path.name, "suffix:", config_path.suffix)
print("parent:", config_path.parent.as_posix())
print("parts:", config_path.parts)

legacy = Path("config") / "app.json"
print("with suffix:", legacy.with_suffix(".yaml").as_posix())
