"""Count words with string methods, a dict and deterministic sorted output."""

text = """the quick brown fox jumps over the lazy dog
the dog barks and the fox runs"""

counts = {}
for line in text.split("\n"):
    for word in line.split():
        word = word.lower()
        if word in counts:
            counts[word] += 1
        else:
            counts[word] = 1

print(f"{len(counts)} distinct words")
print(counts["the"])

for word in sorted(counts):
    count = counts[word]
    if count > 1:
        print(f"{word}: {count}")

print("-".join(["scute", "runs", "native"]))
print("  padded  ".strip())
print("Hello".replace("H", "J"))
print("scute".startswith("sc"), "scute".endswith("te"))
