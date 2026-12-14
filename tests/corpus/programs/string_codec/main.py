"""String transformation utilities: run-length coding, Caesar shifts and words.

Uses the documented string methods (strip, split, join, replace, upper, lower,
find, count, startswith, endswith, startswith/endswith and slicing) to encode,
decode and summarise a fixed sentence.
"""

LOWER = "abcdefghijklmnopqrstuvwxyz"
UPPER = LOWER.upper()
TEXT = "scute compiles python into native code"


def shift_character(character, amount):
    if character in LOWER:
        position = LOWER.find(character)
        return LOWER[(position + amount) % 26]
    if character in UPPER:
        position = UPPER.find(character)
        return UPPER[(position + amount) % 26]
    return character


def caesar(text, amount):
    shifted = []
    for character in text:
        shifted.append(shift_character(character, amount))
    return "".join(shifted)


def run_length_encode(text):
    if len(text) == 0:
        return ""
    encoded = []
    current = text[0]
    count = 1
    for index in range(1, len(text)):
        character = text[index]
        if character == current:
            count += 1
        else:
            encoded.append(current + str(count))
            current = character
            count = 1
    encoded.append(current + str(count))
    return "".join(encoded)


def run_length_decode(text):
    decoded = []
    index = 0
    while index < len(text):
        character = text[index]
        index += 1
        digits = ""
        while index < len(text) and text[index] in "0123456789":
            digits += text[index]
            index += 1
        count = int(digits)
        for _ in range(count):
            decoded.append(character)
    return "".join(decoded)


def is_palindrome(text):
    letters = []
    for character in text.lower():
        if character in LOWER:
            letters.append(character)
    joined = "".join(letters)
    return joined == joined[::-1]


encoded = run_length_encode(TEXT)
decoded = run_length_decode(encoded)
print("text:", TEXT)
print("length:", len(TEXT), "unique letters:", len(sorted(set(TEXT.replace(" ", "")))))
print("encoded:", encoded)
print("decoded:", decoded, "round trip:", decoded == TEXT)

shifted = caesar(TEXT, 3)
back = caesar(shifted, -3)
print("shifted:", shifted)
print("restored:", back, "round trip:", back == TEXT)
print("uppercase shift:", caesar("Scute!", 5))

words = TEXT.split(" ")
print("word count:", len(words))
print("word lengths:", [len(word) for word in words])
longest = sorted([(len(word), word) for word in words])[-1]
print("longest:", longest[1], "length:", longest[0])
print("words ending in e:", [word for word in words if word.endswith("e")])
print("words starting with n:", [word for word in words if word.startswith("n")])

title = " ".join([word[0].upper() + word[1:] for word in words])
print("title:", title)
print("contains native:", TEXT.count("native"), "find code:", TEXT.find("code"))
print("replace:", TEXT.replace("python", "Python").replace("native", "NATIVE"))
print("padded:", "[" + "  " + TEXT.strip() + "  ".strip() + "]")
print("split commas:", "a,b,,c".split(","))
print("join:", "|".join(["x", "y", "z"]))
print("reverse:", " ".join(words[::-1]))

print("palindromes:")
for candidate in ["level", "Never odd or even", "scute", "A man, a plan, a canal: Panama"]:
    print(f"  {candidate!r}: {is_palindrome(candidate)}")
