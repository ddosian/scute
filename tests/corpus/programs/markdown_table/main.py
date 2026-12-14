"""Parse an embedded Markdown table, align columns and summarise the rows.

A small text-processing task that combines parsing, string padding,
comprehensions, sorting tuples and fixed-point number formatting.
"""

SOURCE = "\n".join([
    "| Item         | Units | Unit Price |",
    "|:-------------|------:|-----------:|",
    "| Steel bolt   | 40    | 12.50      |",
    "| Brass nut    | 8     | 21.00      |",
    "| Copper wire  | 3     | 95.00      |",
    "| Iron plate   | 12    | 18.00      |",
    "| Lock washer  | 120   | 1.25       |",
])


def split_cells(line):
    line = line.strip()
    parts = line.split("|")
    return [part.strip() for part in parts[1:-1]]


def alignment(cell):
    if cell.startswith(":") and cell.endswith(":"):
        return "center"
    if cell.endswith(":"):
        return "right"
    return "left"


def pad(text, width, mode):
    gap = width - len(text)
    if gap <= 0:
        return text
    if mode == "right":
        return (" " * gap) + text
    if mode == "center":
        left = gap // 2
        return (" " * left) + text + (" " * (gap - left))
    return text + (" " * gap)


lines = SOURCE.split("\n")
header = split_cells(lines[0])
separator = split_cells(lines[1])
alignments = [alignment(cell) for cell in separator]
rows = []
for line in lines[2:]:
    cells = split_cells(line)
    rows.append({
        "item": cells[0],
        "units": int(cells[1]),
        "price": float(cells[2]),
    })

for row in rows:
    row["value"] = row["units"] * row["price"]

headers = ["Item", "Units", "Unit Price", "Value"]
cell_rows = []
for row in rows:
    cell_rows.append([
        row["item"],
        str(row["units"]),
        f"{row['price']:.2f}",
        f"{row['value']:.2f}",
    ])
display_align = alignments + ["right"]

widths = []
for index in range(len(headers)):
    width = len(headers[index])
    for cells in cell_rows:
        if len(cells[index]) > width:
            width = len(cells[index])
    widths.append(width)


def render(cells, modes):
    padded = []
    for index in range(len(cells)):
        padded.append(pad(cells[index], widths[index], modes[index]))
    return "| " + " | ".join(padded) + " |"


print("parsed rows:", len(rows))
print("alignments:", alignments)
print(render(headers, display_align))
rule = []
for width in widths:
    rule.append("-" * width)
print("|" + "|".join(rule) + "|")
for cells in cell_rows:
    print(render(cells, display_align))

total = sum(row["value"] for row in rows)
units = sum(row["units"] for row in rows)
print(f"total value: {total:.2f}")
print(f"total units: {units}")
print(f"average line value: {total / len(rows):.2f}")

ranked = []
for row in rows:
    ranked.append((row["value"], row["item"]))
ranked.sort()
print("ranked by value:")
for value, item in ranked[::-1]:
    print(f"  {item}: {value:.2f}")

by_unit_price = []
for row in rows:
    if row["price"] >= 20:
        by_unit_price.append(row["item"])
print("premium items:", sorted(by_unit_price))
print("cheapest:", ranked[0][1])
print("most valuable units:", [row["item"] for row in rows if row["units"] >= 40])
