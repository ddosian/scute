"""Validate structured records with regular expressions.

Named groups extract fields, fullmatch checks record formats, finditer scans
embedded identifiers, and substitution redacts email addresses in a log.
"""

import re

EMAIL = re.compile(r"(?P<user>[a-z0-9._]+)@(?P<host>[a-z0-9]+)\.(?P<domain>[a-z]{2,})")
DATE = re.compile(r"(?P<year>[0-9]{4})-(?P<month>[0-9]{2})-(?P<day>[0-9]{2})")
CODE = re.compile(r"[A-Z]{3}-[0-9]{4}")

LINES = [
    "ada@example.com | 2024-10-05 | ABC-1234",
    "grace@lab.org | 2024-13-40 | XYZ-0001",
    "bad-email | 2024-01-02 | QWE-9999",
    "alan@uni.edu | 2024-02-29 | BAD-12",
    "modern@sub.domain.io | 2023-12-31 | ZZ9-0000",
]

clean = []
for line in LINES:
    fields = [field.strip() for field in line.split("|")]
    email = EMAIL.fullmatch(fields[0])
    date = DATE.fullmatch(fields[1])
    code = CODE.fullmatch(fields[2])
    if email is None:
        print("invalid email:", fields[0])
    if date is None:
        print("invalid date:", fields[1])
    if code is None:
        print("invalid code:", fields[2])
    if email is None or date is None or code is None:
        continue
    year = int(date.group("year"))
    month = int(date.group("month"))
    day = int(date.group("day"))
    if month < 1 or month > 12 or day < 1 or day > 31:
        print("out of range date:", fields[1])
        continue
    clean.append({
        "user": email.group("user"),
        "host": email.group("host"),
        "year": year,
        "month": month,
        "day": day,
        "code": code.group(0),
    })

print("clean records:", len(clean))
for record in clean:
    print(f"  {record['user']}@{record['host']} {record['year']}/{record['month']}/{record['day']} {record['code']}")

combined = "\n".join(LINES)
hosts = EMAIL.findall(combined)
print("email matches:", len(hosts))
for groups in EMAIL.findall(combined):
    print("  groups:", groups)

codes = CODE.findall(combined)
print("codes:", codes)
years = [match.group("year") for match in DATE.finditer(combined)]
print("years:", years)
print("distinct years:", sorted(set(years)))

lowered = re.sub(r"[A-Z]+", lambda found: found.group(0).lower(), combined)
print("lowered first line:", lowered.split("\n")[0])

redacted = EMAIL.sub("<email>", combined)
print("redacted:")
for line in redacted.split("\n"):
    print(" ", line)

tokens = re.split(r"\s*\|\s*|\n", LINES[0])
print("tokens:", tokens)
escaped = re.escape("a.b*c")
print("escaped:", escaped, "matches literal:", re.fullmatch(escaped, "a.b*c") is not None)

print("search http:", re.search(r"https?://[a-z.]+", "see http://example.org now").group(0))
print("count digits:", len(re.findall(r"[0-9]+", combined)))

try:
    re.compile(r"([a-z]")
except re.error as error:
    print("regex error raised:", isinstance(error, re.error))
