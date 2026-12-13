#!/usr/bin/env python3
"""Emit CPython tokenizer and compiler facts for Scute's differential tests.

Usage:

    python3 lexer_oracle.py tokens FILE...
    python3 lexer_oracle.py compile FILE...

The tokenizer mode calls tokenize.generate_tokens on decoded text, so the
stream has no ENCODING token and positions refer to the original text. The
compile mode reports whether compile(..., "exec") accepts the file and whether
the failure, if any, is a SyntaxError (TabError and IndentationError included).

Both modes write one JSON array to stdout and nothing to stderr for the inputs
used by the test suite.
"""

import io
import json
import sys
import token
import tokenize


def decode(path):
    with open(path, "rb") as handle:
        data = handle.read()
    # UTF-8 with optional BOM, matching Scute's source loader.
    return data.decode("utf-8-sig")


def tokenize_one(path):
    text = decode(path)
    result = []
    for tok in tokenize.generate_tokens(io.StringIO(text).readline):
        result.append(
            {
                "type": token.tok_name[tok.type],
                "string": tok.string,
                "start": list(tok.start),
                "end": list(tok.end),
            }
        )
    return {"path": path, "tokens": result}


def compile_one(path):
    with open(path, "rb") as handle:
        data = handle.read()
    try:
        compile(data, path, "exec")
    except SyntaxError as exc:
        return {
            "path": path,
            "ok": False,
            "syntax_error": True,
            "type": type(exc).__name__,
            "message": str(exc),
        }
    except Exception as exc:  # noqa: BLE001 - surface unexpected oracle failures
        return {
            "path": path,
            "ok": False,
            "syntax_error": False,
            "type": type(exc).__name__,
            "message": str(exc),
        }
    return {"path": path, "ok": True, "syntax_error": False}


def main(argv):
    if len(argv) < 2 or argv[1] not in ("tokens", "compile"):
        print(__doc__, file=sys.stderr)
        return 2
    mode, paths = argv[1], argv[2:]
    records = []
    for path in paths:
        try:
            record = tokenize_one(path) if mode == "tokens" else compile_one(path)
        except Exception as exc:  # noqa: BLE001 - JSON must stay well formed
            record = {"path": path, "error": f"{type(exc).__name__}: {exc}"}
        records.append(record)
    json.dump(records, sys.stdout, ensure_ascii=False, sort_keys=True)
    sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
