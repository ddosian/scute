"""Parse an embedded web-server log with a regular expression.

Counts requests per path and status, reports the busiest paths, sums response
bytes, extracts failures and redacts client addresses. This mirrors what a
small operations script does with `re` and `collections.Counter`.
"""

import re
from collections import Counter

LOG = "\n".join([
    '10.0.0.1 - - [10/Oct/2024:13:55:36 +0000] "GET /index.html HTTP/1.1" 200 1043',
    '10.0.0.2 - - [10/Oct/2024:13:55:37 +0000] "GET /about HTTP/1.1" 200 512',
    '10.0.0.1 - - [10/Oct/2024:13:55:38 +0000] "POST /api/items HTTP/1.1" 201 88',
    '10.0.0.3 - - [10/Oct/2024:13:55:39 +0000] "GET /missing HTTP/1.1" 404 153',
    '10.0.0.2 - - [10/Oct/2024:13:55:40 +0000] "GET /index.html HTTP/1.1" 200 1043',
    '10.0.0.4 - - [10/Oct/2024:13:55:41 +0000] "DELETE /api/items/7 HTTP/1.1" 500 0',
    '10.0.0.1 - - [10/Oct/2024:13:55:42 +0000] "GET /about HTTP/1.1" 200 512',
    '10.0.0.5 - - [10/Oct/2024:13:55:43 +0000] "GET /index.html HTTP/1.1" 304 0',
])

pattern = re.compile(
    r'([^ ]+) [^ ]+ [^ ]+ \[([^]]+)\] "([A-Z]+) ([^ ]+) HTTP/1.1" ([0-9]+) ([0-9]+)'
)

records = []
for line in LOG.split("\n"):
    match = pattern.match(line)
    if match is None:
        print("unparsed:", line)
        continue
    records.append(
        {
            "ip": match.group(1),
            "time": match.group(2),
            "method": match.group(3),
            "path": match.group(4),
            "status": int(match.group(5)),
            "bytes": int(match.group(6)),
        }
    )

print("requests:", len(records))
for record in records:
    print(f"  {record['method']} {record['path']} -> {record['status']} ({record['bytes']} bytes)")

paths = Counter()
methods = Counter()
statuses = Counter()
total_bytes = 0
for record in records:
    paths[record["path"]] += 1
    methods[record["method"]] += 1
    statuses[record["status"]] += 1
    total_bytes += record["bytes"]

print("total bytes:", total_bytes)
print("methods:", sorted(methods.items()))
print("statuses:", sorted(statuses.items()))

busiest = []
for path in paths:
    busiest.append((paths[path], path))
busiest.sort()
print("busiest paths:")
for count, path in busiest[::-1]:
    print(f"  {path}: {count}")

failures = [record for record in records if record["status"] >= 400]
print("failures:", len(failures))
for record in failures:
    print(f"  {record['status']} {record['method']} {record['path']}")

redacted = re.sub(r"([0-9]+)\.([0-9]+)\.([0-9]+)\.([0-9]+)", "<client>", LOG)
print("redacted first line:", redacted.split("\n")[0])

index_hits = re.findall(r'GET (/[^ ]*) HTTP', LOG)
print("GET paths:", index_hits)
print("unique GET paths:", len(set(index_hits)))
