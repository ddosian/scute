"""Summarise a short document: word frequency, sentences and characters.

A typical text-processing task: tokenise, count, rank and render a small,
deterministic report. It exercises `re`, dicts, sorting of tuples and
f-strings without relying on anything outside the documented subset.
"""

import re

TEXT = "\n".join([
    "Scute compiles Python to native code. A compiler should refuse what it",
    "cannot do; a compiler should never guess. Python programs read cleanly when",
    "the data structures are simple. Simple data structures make simple programs.",
    "The compiler is small, the programs are real, and the output is deterministic.",
])

words = re.findall(r"[a-z]+", TEXT.lower())
counts = {}
for word in words:
    counts[word] = counts.get(word, 0) + 1

ranked = []
for word in counts:
    ranked.append((counts[word], word))
ranked.sort()

sentences = []
for sentence in re.split(r"[.!?]+", TEXT):
    sentence = sentence.strip()
    if sentence:
        sentences.append(sentence)

letters = 0
for word in words:
    letters += len(word)

print(f"{len(words)} words, {len(counts)} distinct, {letters} letters")
print(f"{len(sentences)} sentences")
print(f"{len(words) / len(sentences):.1f} words per sentence")

print("most common:")
for count, word in ranked[::-1][:5]:
    print(f"  {word} x{count}")

print("longest words:")
longest = []
for word in counts:
    longest.append((len(word), word))
longest.sort()
for length, word in longest[::-1][:3]:
    print(f"  {word} ({length})")

print("sentences starting with 'the':")
for sentence in sentences:
    if sentence.startswith("the"):
        print(" ", sentence)

print("normalised:", " ".join(TEXT.lower().replace(";", "").replace(".", "").split()))
