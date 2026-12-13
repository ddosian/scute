"""String indexing by Unicode code point, including negative indices."""

text = "aé👍z"
print(text)
print(len(text))

print(text[0])
print(text[1])
print(text[2])
print(text[3])

print(text[-1])
print(text[-2])
print(text[-3])
print(text[-4])

print(text[1] == "é")
print(text[2] == "👍")
print(text[-1] == "z")
print(text[0] == "a")

ascii_text = "abcdef"
print(ascii_text[0])
print(ascii_text[5])
print(ascii_text[-1])
print(ascii_text[-6])
print(ascii_text[0] == "a" and ascii_text[-1] == "f")
print(ascii_text[1], ascii_text[2], ascii_text[3])

for index in range(len(text)):
    print(index, text[index])

for character in text:
    print(character)

count = 0
for character in text:
    count = count + 1
print(count)
print(len(text))
print(count == len(text))

characters = []
for index in range(len(text)):
    characters = characters + [text[index]]
print(characters)

print([text[index] for index in range(len(text))])
print([text[-index] for index in range(1, len(text) + 1)])

total = 0
for index in range(len(ascii_text)):
    if ascii_text[index] in "aeiou":
        total = total + 1
print(total)
