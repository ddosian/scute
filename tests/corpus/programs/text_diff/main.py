"""Word-level diff between two short texts using a longest common subsequence.

The dynamic-programming table is filled bottom-up, then an edit script is
reconstructed and rendered with stable +/-/= markers and a small change report.
"""

OLD_TEXT = "the compiler reads the source and checks every symbol before lowering"
NEW_TEXT = "the compiler parses the source and verifies every symbol before native lowering"


def tokenize(text):
    cleaned = text.lower().replace(",", " ").replace(".", " ")
    return cleaned.split()


def lcs_table(left, right):
    rows = len(left)
    cols = len(right)
    table = []
    for _ in range(rows + 1):
        table.append([0] * (cols + 1))
    i = rows - 1
    while i >= 0:
        j = cols - 1
        while j >= 0:
            if left[i] == right[j]:
                table[i][j] = table[i + 1][j + 1] + 1
            else:
                down = table[i + 1][j]
                across = table[i][j + 1]
                table[i][j] = down if down >= across else across
            j -= 1
        i -= 1
    return table


def diff_tokens(left, right):
    table = lcs_table(left, right)
    ops = []
    i = 0
    j = 0
    while i < len(left) and j < len(right):
        if left[i] == right[j]:
            ops.append(("=", left[i]))
            i += 1
            j += 1
        elif table[i + 1][j] >= table[i][j + 1]:
            ops.append(("-", left[i]))
            i += 1
        else:
            ops.append(("+", right[j]))
            j += 1
    while i < len(left):
        ops.append(("-", left[i]))
        i += 1
    while j < len(right):
        ops.append(("+", right[j]))
        j += 1
    return ops


old_words = tokenize(OLD_TEXT)
new_words = tokenize(NEW_TEXT)
operations = diff_tokens(old_words, new_words)

print("old tokens:", len(old_words))
print("new tokens:", len(new_words))

removed = [word for sign, word in operations if sign == "-"]
added = [word for sign, word in operations if sign == "+"]
kept = [word for sign, word in operations if sign == "="]
print("removed:", removed)
print("added:", added)
print("kept:", kept)

hunks = []
current = []
for sign, word in operations:
    if sign == "=":
        if current:
            hunks.append(current)
            current = []
    else:
        current.append((sign, word))
if current:
    hunks.append(current)
print("change hunks:", len(hunks))
for index in range(len(hunks)):
    chunk = hunks[index]
    before = [word for sign, word in chunk if sign == "-"]
    after = [word for sign, word in chunk if sign == "+"]
    print(f"  hunk {index + 1}: -{before} +{after}")

print("edit script:")
line = []
for sign, word in operations:
    line.append(sign + word)
for index in range(0, len(line), 6):
    print("  " + " ".join(line[index:index + 6]))

similarity = (2.0 * len(kept)) / (len(old_words) + len(new_words))
print(f"similarity: {similarity:.3f}")

if len(added) > 0:
    print("first insertion:", added[0], "at new index", new_words.index(added[0]))
if len(removed) > 0:
    print("last removal:", removed[-1], "at old index", old_words.index(removed[-1]))
